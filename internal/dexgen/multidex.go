package dexgen

import "fmt"

const privateAccess = 0x0002

// The emitter builds a symbolic image first. ART loads the resulting shards
// with the same application class loader, so package access works across DEX
// files. Keep the entry class and the manifest launcher first in the layout.
func (d *dexFile) writeAPK(entry *class, limit int) ([][]byte, error) {
	if limit == 0 {
		limit = 65536
	}
	d.registerMetadata()
	if d.fits(limit) {
		image, err := d.write()
		if err != nil {
			return nil, err
		}
		return [][]byte{image}, nil
	}

	names := d.referenceNames()
	for size := 64; ; size /= 2 {
		classes := d.apkClasses(entry, size)
		files, oversized := partitionDEX(classes, names, limit)
		if oversized == "" {
			images := make([][]byte, len(files))
			for i, file := range files {
				image, err := file.write()
				if err != nil {
					return nil, fmt.Errorf("APK DEX %d: %w", i+1, err)
				}
				images[i] = image
			}
			return images, nil
		}
		if size == 1 {
			return nil, fmt.Errorf("DEX identifier pool limit exceeded (%d) by class %s and its references", limit, oversized)
		}
	}
}

func (d *dexFile) apkClasses(entry *class, size int) []*class {
	primary := &class{name: entry.name, super: entry.super}
	classes := []*class{primary}
	for _, c := range d.classes {
		if c.name == launcherDesc {
			classes = append(classes, c)
		}
	}
	for _, c := range d.classes {
		if c != entry && c.name != launcherDesc {
			classes = append(classes, c)
		}
	}

	var shard *class
	members := size
	next := func() *class {
		if members == size {
			shard = &class{name: fmt.Sprintf("Lrunescript/generated/Code%06d;", len(classes)), super: objectDesc}
			classes = append(classes, shard)
			members = 0
		}
		members++
		return shard
	}
	for _, m := range entry.methods {
		if m.ref.name == "main" {
			primary.methods = append(primary.methods, m)
			continue
		}
		c := next()
		m.ref.owner = c.name
		m.flags &^= privateAccess
		c.methods = append(c.methods, m)
	}
	for _, f := range entry.fields {
		c := next()
		f.ref.owner = c.name
		f.flags &^= privateAccess
		c.fields = append(c.fields, f)
	}
	return classes
}

// Invert the original pools to resolve instruction fixups by symbol identity.
// Method and field references still point to the original reference objects so
// changes to a definition's owner are observed at every call or access site.
type references struct {
	strings map[*symbol]string
	types   map[*symbol]string
	methods map[*symbol]*methodRef
	fields  map[*symbol]*fieldRef
}

func (d *dexFile) referenceNames() references {
	r := references{map[*symbol]string{}, map[*symbol]string{}, map[*symbol]*methodRef{}, map[*symbol]*fieldRef{}}
	for name, s := range d.strings {
		r.strings[s] = name
	}
	for name, s := range d.types {
		r.types[s] = name
	}
	for _, m := range d.methods {
		r.methods[&m.symbol] = m
	}
	for _, f := range d.fields {
		r.fields[&f.symbol] = f
	}
	return r
}

func (r references) resolve(d *dexFile, s *symbol) *symbol {
	if name, ok := r.strings[s]; ok {
		return d.str(name)
	}
	if name, ok := r.types[s]; ok {
		return d.typ(name)
	}
	if m := r.methods[s]; m != nil {
		return &d.method(m.owner, m.name, m.proto.result, m.proto.params...).symbol
	}
	if f := r.fields[s]; f != nil {
		return &d.field(f.owner, f.name, f.typ).symbol
	}
	panic("unknown DEX fixup symbol")
}

func (r references) add(d *dexFile, source *class) {
	c := d.addClass(source.name, source.super)
	c.interfaces = source.interfaces
	for _, f := range source.fields {
		ref := f.ref
		c.fields = append(c.fields, &field{d.field(ref.owner, ref.name, ref.typ), f.flags})
	}
	for _, m := range source.methods {
		method := *m
		ref := m.ref
		method.ref = d.method(ref.owner, ref.name, ref.proto.result, ref.proto.params...)
		method.fixes = make([]fixup, len(m.fixes))
		for i, fix := range m.fixes {
			fix.target = r.resolve(d, fix.target)
			method.fixes[i] = fix
		}
		for _, region := range m.tries {
			for _, handler := range region.handlers {
				d.typ(handler.typ)
			}
		}
		c.methods = append(c.methods, &method)
	}
	for _, iface := range c.interfaces {
		d.typ(iface)
	}
}

func partitionDEX(classes []*class, refs references, limit int) ([]*dexFile, string) {
	var files []*dexFile
	current := newDEX()
	start := 0
	for i, c := range classes {
		refs.add(current, c)
		if current.fits(limit) {
			continue
		}
		if i != start {
			previous := newDEX()
			for _, prior := range classes[start:i] {
				refs.add(previous, prior)
			}
			files = append(files, previous)
			current = newDEX()
			start = i
			refs.add(current, c)
		}
		if !current.fits(limit) {
			return nil, c.name
		}
	}
	return append(files, current), ""
}

//go:build !linux

package stdlib

// CloseSockets releases open socket handles. The package is Linux-only.
func (env *Env) CloseSockets() {}

package stdlib

import "github.com/AurielSolaris/runescript/internal/types"

func init() {
	task := types.NewOpaque("async.Task")
	callback := types.NewFunc(nil, types.VoidT)
	p := &Package{
		Path: "async", Qualifier: "async", NoJavaScript: true,
		Types: map[string]*types.Type{"Task": task},
	}
	// The VM and native runtimes dispatch these calls directly.
	p.add(
		fn("spawn", task, nil, callback),
		fn("after", task, nil, types.Int, callback),
		fn("await", types.VoidT, nil, task),
	)
	register(p)
}

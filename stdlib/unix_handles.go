package stdlib

import "io"

func (env *Env) ownUnixHandle(handle io.Closer) {
	if env.unixHandles == nil {
		env.unixHandles = make(map[io.Closer]struct{})
	}
	env.unixHandles[handle] = struct{}{}
}

func (env *Env) closeUnixHandle(handle io.Closer) error {
	delete(env.unixHandles, handle)
	return handle.Close()
}

// CloseUnixHandles releases the remaining RuneScript-owned Unix resources.
func (env *Env) CloseUnixHandles() {
	for handle := range env.unixHandles {
		env.closeUnixHandle(handle)
	}
}

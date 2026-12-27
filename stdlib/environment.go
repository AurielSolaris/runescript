package stdlib

import (
	"os"
	"strings"

	"github.com/AurielSolaris/runescript/internal/types"
)

func init() {
	s, v := types.StringT, types.VoidT
	p := &Package{Path: "env", Qualifier: "env", NoJavaScript: true}
	p.add(
		envFn("get", s, func(env *Env, a []any) any { return env.getenv(str(a[0])) }, s),
		envFn("has", types.BoolT, func(env *Env, a []any) any { return env.hasEnv(str(a[0])) }, s),
		fn("entries", types.NewArray(s), func(_ []any) any { return os.Environ() }),
		fn("set", v, func(a []any) any {
			name, value := str(a[0]), str(a[1])
			checkEnvName(name)
			if strings.IndexByte(value, 0) >= 0 {
				argFault("environment value must not contain a NUL byte")
			}
			if err := os.Setenv(name, value); err != nil {
				panic(Fault{Type: "Error", Message: err.Error()})
			}
			return nil
		}, s, s),
		fn("unset", v, func(a []any) any {
			name := str(a[0])
			checkEnvName(name)
			if err := os.Unsetenv(name); err != nil {
				panic(Fault{Type: "Error", Message: err.Error()})
			}
			return nil
		}, s),
	)
	register(p)
}

func checkEnvName(name string) {
	if name == "" || strings.ContainsAny(name, "=\x00") {
		argFault("environment variable name must be nonempty and contain neither '=' nor a NUL byte")
	}
}

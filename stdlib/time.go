package stdlib

import (
	"time"

	"github.com/AurielSolaris/runescript/internal/types"
)

// Anchor Unix timestamps once, then advance them with the monotonic clock.
func init() {
	origin := time.Now()
	nanos := func() int64 { return origin.UnixNano() + time.Since(origin).Nanoseconds() }
	seconds := func() float64 { return float64(nanos()) / 1e9 }
	p := &Package{Path: "time", Qualifier: "time"}
	p.add(
		fn("now", types.Float64, func([]any) any { return seconds() }),
		fn("nowNanoSec", types.Int64, func([]any) any { return nanos() }),
		fn("nowMilliSec", types.Int64, func([]any) any { return nanos() / 1e6 }),
		fn("sleep", types.VoidT, func(a []any) any {
			time.Sleep(time.Duration(a[0].(int64)) * time.Millisecond)
			return nil
		}, types.Int),
		fn("last", types.Float64, func(a []any) any { return seconds() - a[0].(float64) }, types.Float64),
	)
	register(p)
}

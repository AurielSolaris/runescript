package stdlib

import (
	"math/big"

	"github.com/AurielSolaris/runescript/internal/types"
)

func init() {
	u, i, b, v := types.Uint, types.Int, types.BoolT, types.VoidT
	uart := &Package{Path: "uart", Qualifier: "uart", NoJavaScript: true}
	uart.add(
		boardOnly("configure", v, u),
		boardOnly("write", v, u),
		boardOnly("read", i),
	)
	register(uart)

	spi := &Package{Path: "spi", Qualifier: "spi", NoJavaScript: true}
	spi.add(
		boardOnly("configure", v, u, i),
		boardOnly("transfer", u, u),
	)
	register(spi)

	i2c := &Package{Path: "i2c", Qualifier: "i2c", NoJavaScript: true}
	i2c.add(
		boardOnly("configure", v),
		boardOnly("writeByte", b, u, u),
		boardOnly("readByte", i, u),
		boardOnly("readRegister", i, u, u),
	)
	register(i2c)

	pwm := &Package{Path: "pwm", Qualifier: "pwm", NoJavaScript: true}
	pwm.add(
		boardOnly("configure", v, i, u, u),
		boardOnly("write", v, i, u),
	)
	register(pwm)

	interrupts := &Package{Path: "interrupts", Qualifier: "interrupts", NoJavaScript: true}
	interrupts.add(
		boardOnly("watch", v, i, u),
		boardOnly("unwatch", v, i),
		boardOnly("take", u, i),
	)
	interrupts.Consts["falling"] = Const{Int: big.NewInt(4)}
	interrupts.Consts["rising"] = Const{Int: big.NewInt(8)}
	interrupts.Consts["both"] = Const{Int: big.NewInt(12)}
	register(interrupts)
}

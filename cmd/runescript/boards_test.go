package main

import (
	"strings"
	"testing"
)

func TestBoardCLI(t *testing.T) {
	blink := write(t, `package test;
use "std:boards";
use "std:gpio";
protected int main() {
    boards.compile("pico");
    gpio.autoconf();
    gpio.write(gpio.led(), true);
    return 0;
}`)
	pick := write(t, `package test;
use "std:gpio";
protected int main() { gpio.configure(0, gpio.pullDown); return 0; }`)
	unknown := write(t, `package test; use "std:boards";
protected int main() { boards.compile("pico2-w"); return 0; }`)
	nested := write(t, `package test; use "std:boards";
protected int main() { if (true) { boards.compile("pico"); } return 0; }`)
	dynamic := write(t, `package test; use "std:boards";
protected int main() { boards.compile(id()); return 0; }
private string id() { return "pico"; }`)
	bad := write(t, `package test; use "std:gpio";
protected int main() { gpio.configure(40, gpio.output); return 0; }`)
	host := write(t, `package test; use "std:boards"; use "std:gpio";
protected int main() {
    trace(boards.supported("pico"), boards.name("pico"), boards.architecture("pico"));
    trace(boards.logicMillivolts("pico"), boards.fiveVoltTolerant("pico"));
    trace(boards.gpioSupports("pico", 0, gpio.pullUp), boards.gpioSupports("pico", 25, gpio.input));
    return 0;
}`)

	for _, tc := range []struct {
		name   string
		args   []string
		code   int
		output string
	}{
		{"list", []string{"boards"}, 0, "pico\tRaspberry Pi Pico"},
		{"source selection", []string{"check", blink}, 0, ""},
		{"CLI selection", []string{"check", "--board", "pico", pick}, 0, ""},
		{"conflict", []string{"check", "--board", "pico-w", blink}, exitCompileError, "conflicts"},
		{"unsupported board", []string{"check", unknown}, exitCompileError, "unknown board"},
		{"nested declaration", []string{"check", nested}, exitCompileError, "first statement"},
		{"dynamic declaration", []string{"check", dynamic}, exitCompileError, "constant board ID"},
		{"invalid pin", []string{"check", "--board", "pico", bad}, exitCompileError, "ASX-TARGET-011"},
		{"registration", []string{"run", host}, 0, "true Raspberry Pi Pico (RP2040) cortex-m0+\n3300 false\ntrue false"},
		{"reject VM", []string{"run", blink}, exitCompileError, "declares board target"},
		{"reject register VM", []string{"run", "--register-vm", blink}, exitCompileError, "declares board target"},
		{"reject JavaScript", []string{"build", blink}, exitCompileError, "declares board target"},
		{"reject host GPIO", []string{"run", pick}, exitCompileError, "requires a board build"},
		{"reject Linux native", []string{"build", "--target", "native", blink}, exitCompileError, "declares board target"},
		{"reject WebAssembly", []string{"build", "--target", "wasm", blink}, exitCompileError, "declares board target"},
		{"invalid output format", []string{"build", "--target", "board", "--emit", "uf2", blink}, exitUsage, "unknown board artifact"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output strings.Builder
			if code := cli(tc.args, &output, &output); code != tc.code || !strings.Contains(output.String(), tc.output) {
				t.Fatalf("exit %d, want %d, output %q, want %q", code, tc.code, output.String(), tc.output)
			}
		})
	}
}

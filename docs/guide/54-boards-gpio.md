# 54. Embedded boards and GPIO

`std:boards` exposes board selection and hardware profiles. `std:gpio`
configures and accesses digital pins in a board build. Run `runescript boards`
to list the supported build targets.

## Select and compile a board

`boards.compile("pico");` declares the target of the whole program, including
its imported functions. Put it first in `protected int main()`. The compiler
checks the board ID, records it in the IR and removes the declaration before
emitting executable code. The CLI can also select a board through
`--board pico`. When both are supplied, their IDs must match.

```sh
go build -o /tmp/runescript ./cmd/runescript
/tmp/runescript boards
/tmp/runescript check examples/boards/pico-blink.rsc
/tmp/runescript build --target board --emit asm examples/boards/pico-blink.rsc
/tmp/runescript build --target board --emit obj examples/boards/pico-blink.rsc
/tmp/runescript build --target board --emit elf examples/boards/pico-blink.rsc
```

Checking uses the board registry and validates the reachable program without an
external toolchain. Assembly and object builds require LLVM `clang` with ARM
support. Linking an ELF also requires `ld.lld`. Place both on `PATH`. Clang
targets Cortex-M0+ Thumb using the ARM EABI, with a freestanding C runtime and
a linker script. The project adds no Go dependencies or Pico SDK dependency.
LLVM uses the Apache 2.0 license with LLVM exceptions. [LLVM license](https://llvm.org/LICENSE.txt)

| Board ID | Hardware | Outputs |
| --- | --- | --- |
| `pico` | Original non-wireless Raspberry Pi Pico with RP2040, Cortex-M0+, 264 KiB SRAM | Thumb assembly (`.s`), ARM EABI relocatable object (`.o`), SRAM-linked executable ELF (`.elf`) |

The ELF is the default output. It includes a vector table, reset entry and
reserved stack. For debugger deployment, connect an SWD probe, reset and halt
the board, load the ELF into core 0's SRAM, then run from the ELF's entry
symbol `rune_reset`. The image lasts until reset or power loss. USB drag-and-drop,
flash boot images, uploads from RuneScript, and automatic detection of attached
boards are outside this implementation. The Pico W, Pico 2 and other RP2040
boards need their own board profiles and any required peripheral support.
[RP2040 datasheet](https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf)
[Raspberry Pi Pico hardware and SWD](https://www.raspberrypi.com/documentation/microcontrollers/pico-series.html)

## Board API

| Call | Availability | Result |
| --- | --- | --- |
| `boards.compile(string id)` | Board source declaration | Selects the target at build time. Use a constant ID. |
| `boards.isTarget(string id)` | Board build | Whether the selected board matches the constant ID. |
| `boards.spin(uint iterations)` | Board build | Busy-waits for a number of iterations. The wait time depends on CPU clock and instruction timing. |
| `boards.supported(string id)` | Go VM | Whether the registry recognizes the ID. |
| `boards.name(string id)` | Go VM | Board display name. |
| `boards.architecture(string id)` | Go VM | CPU name, such as `cortex-m0+`. |
| `boards.targetTriple(string id)` | Go VM | Toolchain target triple. |
| `boards.sramBytes(string id)` | Go VM | Total SRAM bytes. |
| `boards.logicMillivolts(string id)` | Go VM | Nominal GPIO logic voltage in millivolts. |
| `boards.fiveVoltTolerant(string id)` | Go VM | Whether GPIO tolerates 5 V logic. |
| `boards.gpioSupports(string id, int pin, int mode)` | Go VM | Whether the pin is available and supports that mode. |

Registry property queries raise `ArgumentError` for unknown IDs. The
`supported` query returns false. Build target IDs are case-sensitive.

## Digital GPIO API

| Call | Behavior |
| --- | --- |
| `gpio.led()` | Gives the selected board's onboard LED GPIO number. |
| `gpio.autoconf()` | Configures the onboard LED as an output and drives it low. |
| `gpio.configure(int pin, int mode)` | Sets the pin mux, direction and pull. Outputs start low. |
| `gpio.write(int pin, bool value)` | Drives a configured output low or high. |
| `gpio.read(int pin)` | Samples a configured input and returns a boolean. |

Pin arguments take a compile-time GPIO number or `gpio.led()`. Use
`gpio.input` for input without a pull, `gpio.pullUp` or `gpio.pullDown` for
input with a pull, and `gpio.output` for output. Mode arguments must be
compile-time constants. Configure pins before using them. The runtime
checks the current mode on every read and write, including when
configuration depends on a branch.

On the Pico, GP0–GP22 and GP26–GP28 support digital input, output and
internal pulls. GP25 is reserved as the onboard active-high LED output.
GPIO numbers refer to the signals labeled GP on the pinout. Physical
header positions use a different numbering scheme. Power rails, ground,
and the pins connected to board circuitry are excluded from the GPIO API.
Use 3.3 V logic and observe the board's load and wiring limits. Pico GPIO
is **not 5 V tolerant**. [Raspberry Pi Pico datasheet and pinout](https://datasheets.raspberrypi.com/pico/pico-datasheet.pdf)

## Blink the onboard LED

The complete source is [pico-blink.rsc](../../examples/boards/pico-blink.rsc).
It needs only the board's onboard LED:

```rsc
package examples.boards;

use "std:boards";
use "std:gpio";

private void blink() {
    gpio.write(gpio.led(), true);
    boards.spin(1000000);
    gpio.write(gpio.led(), false);
    boards.spin(1000000);
}

protected int main() {
    boards.compile("pico");
    gpio.autoconf();
    while (true) {
        blink();
    }
    return 0;
}
```

For an external input on GP0, configure it with
`gpio.configure(0, gpio.pullUp);` and sample it with `gpio.read(0)`. A
normally open switch between GP0 and ground reads high when open and low
when closed.

## Runtime limits and tests

The backend supports non-null `bool`, `int`, `uint`, `int32` and `uint32`
values, local variables, direct nonrecursive calls, conditions, loops,
comparisons, boolean and bitwise operations, and checked integer addition
and subtraction. The build diagnoses unsupported features in reachable
code. Firmware runs on core 0 with interrupts disabled. Returning from
`main` stops execution. There is no console, timer-calibrated sleep, ADC,
PWM, PIO, interrupt API, or multicore runtime.

On a runtime error, firmware stores a code in the ELF symbol
`rune_fault_code` and stops. The codes are 1 for integer overflow, 2 for
writing without output mode, 3 for reading without an input mode, and 4
for a processor exception. GPIO outputs retain their last state when
execution stops.

```sh
go test ./internal/boards ./internal/boardgen ./cmd/runescript
go test ./...
```

The tests check target selection, pin capabilities, generated register
operations, and the ARM object and ELF layout. Cross-toolchain tests run
when the requisite LLVM tools are available. Target artifact inspection
and register mocks verify the compiler path. Physical bring-up requires
a Pico and an SWD probe.

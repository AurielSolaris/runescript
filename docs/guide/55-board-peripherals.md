# 55. Pico peripheral modules

The `pico`, `pico-w`, and `pico2` board targets support hardware UART, SPI,
I²C, PWM, and GPIO edge interrupts in SRAM firmware. The compiler checks the
constant configuration parameters and pins before cross-compiling. The
firmware checks pin ownership and state-dependent requirements at runtime.

| Module | Controller or mode | GPIO assignments |
| --- | --- | --- |
| `std:uart` | UART0, 8N1 | GP0 TX, GP1 RX |
| `std:spi` | SPI0 controller, 8-bit Motorola frames, automatic active-low CS | GP16 RX, GP17 CS, GP18 SCK, GP19 TX |
| `std:i2c` | I²C0 controller, standard mode, 7-bit addressing | GP4 SDA, GP5 SCL |
| `std:pwm` | Edge-aligned PWM with one configured output per slice | Any output-capable GPIO, including the onboard LED on Pico and Pico 2 |
| `std:interrupts` | Core 0 GPIO edge interrupts | Any available input-capable GPIO |

Use GP signal numbers and 3.3 V logic. Connect a common ground when wiring
an external device. Use external pull-ups to 3.3 V on SDA and SCL for I²C.
Use a pull-up on SPI CS if the peripheral must stay deselected during reset
and startup. The Pico 2 GPIO input restrictions also apply to peripheral
wiring. [Pico family pinouts](https://www.raspberrypi.com/documentation/microcontrollers/pico-series.html)
[RP2040 datasheet](https://datasheets.raspberrypi.com/rp2040/rp2040-datasheet.pdf)
[RP2350 datasheet and errata](https://datasheets.raspberrypi.com/rp2350/rp2350-datasheet.pdf)

The serial and PWM modules establish a 12 MHz crystal-derived system
clock when first configured. Each UART, SPI, or I²C controller is
configured once for the lifetime of the program. A configured controller
owns its pins. Keep those pins free of other GPIO or peripheral
configurations. A conflicting claim stops execution with
`rune_fault_code` 5. Hardware polling is bounded and stops execution
with code 6 on timeout. Invalid state or data stops execution with code 7.

## UART

Use `use "std:uart";`.

| Call | Behavior |
| --- | --- |
| `uart.configure(uint baud)` | Configures UART0. Baud is a compile-time integer from 300 through 750000, rounded to the nearest hardware divisor. |
| `uart.write(uint value)` | Sends one byte and waits for transmission to finish. |
| `uart.read()` | Returns an `int` byte, or `-1` when the receive FIFO is empty. A receive error stops execution with fault code 7. |

## SPI

Use `use "std:spi";`.

| Call | Behavior |
| --- | --- |
| `spi.configure(uint maxHz, int mode)` | Configures SPI0. Use a constant clock limit from 185 Hz to 6 MHz and a mode from 0 through 3. The actual clock is the highest representable frequency at or below the limit. |
| `spi.transfer(uint value)` | Sends one byte and returns the received `uint` byte. Each call forms a separate hardware-CS frame. |

The initial API supports one-byte frames. Devices that require CS to remain
asserted across a multi-byte command need a future transaction API.

## I²C

Use `use "std:i2c";`.

| Call | Behavior |
| --- | --- |
| `i2c.configure()` | Configures I²C0 for standard mode, up to 100 kHz. |
| `i2c.writeByte(uint address, uint value)` | Writes one byte with a STOP and returns whether the transfer completed without a controller abort. |
| `i2c.readByte(uint address)` | Reads one byte and returns it as an `int`. Returns `-1` on controller abort, such as an address NACK. |
| `i2c.readRegister(uint address, uint index)` | Sends the one-byte register index and reads one byte with a repeated START, then STOP. Returns `-1` on abort. |

Use 7-bit addresses from 8 through 119. The firmware checks byte values and
addresses supplied by runtime expressions before sending them.

## PWM

Use `use "std:pwm";`.

| Call | Behavior |
| --- | --- |
| `pwm.configure(int pin, uint divisor, uint period)` | Starts PWM with zero duty. The pin and period are compile-time constants. The divisor is 1–255 and the period is 2–65535 counter ticks. |
| `pwm.write(int pin, uint level)` | Sets the on-time in ticks. Zero is off and a level equal to the period is fully on. |

The PWM frequency is 12 MHz divided by the divisor and period. Pins
share hardware slices. The slice is `(GP >> 1) & 7`, so GP8, GP9,
GP24, and GP25 address the same slice. The firmware permits one output
pin per slice and rejects a second claim. It accepts configuration of
the same pin again and resets duty to zero.

## GPIO edge interrupts

Use `use "std:interrupts";`. First configure the pin as a GPIO input
with the desired pull.

| Call | Behavior |
| --- | --- |
| `interrupts.watch(int pin, uint edges)` | Enables interrupts for a constant pin and one of `interrupts.rising`, `interrupts.falling`, or `interrupts.both`. Rewatching replaces the mask and clears prior events. |
| `interrupts.take(int pin)` | Returns and clears the recorded edge mask. Zero means no edge was recorded. Multiple edges of one kind may coalesce. |
| `interrupts.unwatch(int pin)` | Disables edge watching and releases the pin for GPIO reconfiguration. Its input setup remains active. |

The board interrupt handler acknowledges and records the hardware events.
RuneScript reads the recorded edges from its regular control flow. This
interface has no language-level callback or event-count guarantee.

## Build the peripheral example

```sh
runescript build --target board --board pico  -o /tmp/pico-peripherals.elf examples/boards/pico-peripherals.rsc
runescript build --target board --board pico-w -o /tmp/pico-w-peripherals.elf examples/boards/pico-peripherals.rsc
runescript build --target board --board pico2 -o /tmp/pico2-peripherals.elf examples/boards/pico-peripherals.rsc
```

The [example](../../examples/boards/pico-peripherals.rsc) watches a falling
edge on GP2. Each event toggles the PWM duty on GP8 and sends ASCII `0`
or `1` on GP0. To exercise it on hardware, load the ELF over SWD as
described in the [board guide](54-boards-gpio.md). Use a switch between GP2
and ground, a 3.3 V serial adapter on GP0, and a scope or logic analyzer on
GP8. Mechanical bounce can produce more than one event per press.

The deterministic tests model register transactions on both chips and
build assembly, object, and SRAM ELF artifacts independently for all three
board profiles. Physical measurements and attached-device tests require
the boards, an SWD probe, and suitable peripherals.

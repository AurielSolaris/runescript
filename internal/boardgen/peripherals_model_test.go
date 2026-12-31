package boardgen

import (
	"strings"
	"testing"
)

func TestRP2PeripheralRegisterModel(t *testing.T) {
	const harness = `
#include <assert.h>
#include <setjmp.h>
#include <stdint.h>
static jmp_buf fault;
static unsigned masked;
static _Noreturn void rune_fault(uint32_t code) { longjmp(fault, code); }
static volatile uint32_t *model_reg(uint32_t address);
#define REG(address) (*model_reg(address))
#define UART_TX_PIN 0
#define UART_RX_PIN 1
#define SPI_RX_PIN 16
#define SPI_CS_PIN 17
#define SPI_SCK_PIN 18
#define SPI_TX_PIN 19
#define I2C_SDA_PIN 4
#define I2C_SCL_PIN 5
`
	const model = `
static unsigned count;
static struct cell { uint32_t address, value; } cells[128];
static struct cell *pending;
static uint32_t reset_done = 0xffffffffu, i2c_enabled, irq_raw, irq_mask;
static uint32_t i2c_events = I2C_STOPPED;
static unsigned commands;
static uint32_t i2c_cmd[8];
static struct cell *slot(uint32_t address) {
    for (unsigned i = 0; i < count; i++) if (cells[i].address == address) return &cells[i];
    assert(count < 128);
    cells[count].address = address;
    return &cells[count++];
}
static void commit_pending(void) {
    if (!pending) return;
    uint32_t addr = pending->address;
    uint32_t val = pending->value;
    pending = 0;
    switch (addr) {
    case RESETS_BASE + ATOMIC_SET: reset_done &= ~val; break;
    case RESETS_BASE + ATOMIC_CLR: reset_done |= val; break;
    case I2C_ENABLE: i2c_enabled = val; break;
    case I2C_DATA:
        assert(commands < 8);
        i2c_cmd[commands++] = val;
        break;
    case IO_BANK0 + IO_RAW: irq_raw &= ~val; break;
    case IO_BANK0 + IO_INTE + ATOMIC_CLR: irq_mask &= ~val; break;
    case IO_BANK0 + IO_INTE + ATOMIC_SET: irq_mask |= val; break;
    }
}
static volatile uint32_t *model_reg(uint32_t addr) {
    commit_pending();
    struct cell *c = slot(addr);
    switch (addr) {
    case RESET_DONE: c->value = reset_done; break;
    case XOSC_BASE + 4: c->value = 1u << 31; break;
    case CLOCKS_BASE + 0x38: c->value = 4; break;
    case CLOCKS_BASE + 0x44: c->value = 1; break;
    case SPI_BASE + 0x0c: c->value = 6; break;
    case I2C_ENABLED: c->value = i2c_enabled; break;
    case I2C_STATUS: c->value = 8; break;
    case I2C_RAW: c->value = i2c_events; break;
    case I2C_DATA:
        if (commands && (i2c_cmd[commands - 1] & I2C_READ)) {
            c->value = 42;
            return &c->value;
        }
        break;
    case IO_BANK0 + IO_INTS: c->value = irq_raw & irq_mask; break;
    }
    pending = c;
    return &c->value;
}
static void expect(uint32_t address, uint32_t value) {
    commit_pending();
    assert(slot(address)->value == value);
}
int main(void) {
    rune_uart_configure(6, 33);
    expect(UART_BASE + 0x24, 6);
    expect(UART_BASE + 0x28, 33);
    expect(IO_BANK0 + 4u, 2);
    expect(IO_BANK0 + 12u, 2);
    rune_uart_write(90);
    expect(UART_BASE, 90);
    assert(rune_uart_read() == 90);
    slot(UART_BASE + 0x18)->value = 16;
    assert(rune_uart_read() == -1);

    rune_spi_configure(2, 5, 3);
    expect(SPI_BASE, 0x5c7);
    expect(SPI_BASE + 0x10, 2);
    expect(IO_BANK0 + 4u + 17u * 8u, 1);
    assert(rune_spi_transfer(37) == 37);

    rune_i2c_configure();
    assert(rune_i2c_write(80, 123));
    assert(i2c_cmd[0] == (123 | I2C_STOP));
    assert(rune_i2c_read_register(80, 1) == 42);
    assert(i2c_cmd[1] == 1 && i2c_cmd[2] == (I2C_RESTART | I2C_READ | I2C_STOP));
    expect(I2C_BASE + 4, 80);
    i2c_events = I2C_ABORT;
    commands = 0;
    assert(rune_i2c_read(80) == -1);

    rune_pwm_configure(9, 12, 1000);
    rune_pwm_write(9, 500);
    expect(PWM_BASE + 4u * 20u + 4u, 12u << 4);
    expect(PWM_BASE + 4u * 20u + 12u, 500u << 16);
    expect(PWM_BASE + 4u * 20u + 16u, 999);
    int code = setjmp(fault);
    if (!code) { rune_pwm_configure(8, 1, 100); assert(0); }
    assert(code == 5);

    code = setjmp(fault);
    if (!code) { rune_gpio_configure(0, GPIO_OUTPUT); assert(0); }
    assert(code == 5);

    rune_gpio_configure(2, GPIO_PULL_UP);
#ifdef RUNE_RP2350
    expect(PADS_BANK0 + 12u, PAD_DEFAULT | PAD_INPUT | PAD_ISOLATE | 8u);
    expect(PADS_BANK0 + 12u + ATOMIC_CLR, PAD_ISOLATE);
#endif
    rune_irq_watch(2, 12);
    expect(NVIC_ISER, 1u << IO_IRQ);
    irq_raw = 8u << 8;
    rune_gpio_irq();
    assert(rune_irq_take(2) == 8);
    assert(rune_irq_take(2) == 0);
    rune_irq_unwatch(2);
    commit_pending();
    assert((irq_mask & (12u << 8)) == 0 && !masked);
    rune_gpio_configure(2, GPIO_OUTPUT);
    return 0;
}
`
	// The host model executes the real ISR and MMIO code. Replace only the
	// instructions that write ARM's PRIMASK with host-visible state.
	irq := strings.NewReplacer(
		`__asm__ volatile("cpsid i" ::: "memory");`, "masked = 1;",
		`__asm__ volatile("cpsie i" ::: "memory");`, "masked = 0;",
	).Replace(rp2Interrupts)
	for _, chip := range []string{"rp2040", "rp2350"} {
		t.Run(chip, func(t *testing.T) {
			prefix := ""
			if chip == "rp2350" {
				prefix = "#define RUNE_RP2350 1\n"
			}
			runRegisterModel(t, prefix+harness+rp2Registers+rp2GPIO+rp2Peripherals+irq+model)
		})
	}
}

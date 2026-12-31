#define IO_BANK0       0x40014000u
#define PADS_BANK0     0x4001c000u
#define SIO_IN         0xd0000004u
#define SIO_OUT_SET    0xd0000014u
#define SIO_OUT_CLR    0xd0000018u
#define SIO_OE_SET     0xd0000024u
#define SIO_OE_CLR     0xd0000028u

enum gpio_mode { GPIO_INPUT, GPIO_OUTPUT, GPIO_PULL_UP, GPIO_PULL_DOWN };

// Zero represents a pin that this program has not configured.
static uint8_t gpio_modes[30];

static void rune_gpio_configure(unsigned pin, enum gpio_mode mode) {
    uint32_t mask = 1u << pin;
    uint32_t pad = (1u << 4) | (1u << 1); // 4mA drive setting, Schmitt trigger
    REG(SIO_OE_CLR) = mask;
    REG(SIO_OUT_CLR) = mask; // Set the output latch before enabling the driver.
    if (mode != GPIO_OUTPUT) {
        pad |= 1u << 6; // Input enable
        if (mode == GPIO_PULL_UP) pad |= 1u << 3;
        if (mode == GPIO_PULL_DOWN) pad |= 1u << 2;
    }
    REG(PADS_BANK0 + 4u + 4u * pin) = pad;
    REG(IO_BANK0 + 4u + 8u * pin) = 5; // SIO with normal overrides
    if (mode == GPIO_OUTPUT) REG(SIO_OE_SET) = mask;
    gpio_modes[pin] = mode + 1;
}

static void rune_gpio_write(unsigned pin, _Bool value) {
    if (gpio_modes[pin] != GPIO_OUTPUT + 1) rune_fault(2);
    if (value) REG(SIO_OUT_SET) = 1u << pin;
    else REG(SIO_OUT_CLR) = 1u << pin;
}

static _Bool rune_gpio_read(unsigned pin) {
    if (!gpio_modes[pin] || gpio_modes[pin] == GPIO_OUTPUT + 1) rune_fault(3);
    return (REG(SIO_IN) & (1u << pin)) != 0;
}

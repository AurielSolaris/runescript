enum gpio_mode { GPIO_INPUT, GPIO_OUTPUT, GPIO_PULL_UP, GPIO_PULL_DOWN };

// Zero represents a pin that this program has not configured.
static uint8_t gpio_modes[30];
static uint8_t pin_owners[30];
enum pin_owner { PIN_FREE, PIN_UART, PIN_SPI, PIN_I2C, PIN_PWM, PIN_IRQ };

static void check_pin_owner(unsigned pin, enum pin_owner owner) {
    if (pin_owners[pin] != PIN_FREE && pin_owners[pin] != owner) rune_fault(5);
}

static void rune_pin_mux(unsigned pin, unsigned function, uint32_t pad) {
    uint32_t pad_reg = PADS_BANK0 + 4u + 4u * pin;
    REG(pad_reg) = pad | PAD_ISOLATE;
    REG(IO_BANK0 + 4u + 8u * pin) = function;
#ifdef RUNE_RP2350
    REG(pad_reg + ATOMIC_CLR) = PAD_ISOLATE;
#endif
}

static void claim_pin(unsigned pin, enum pin_owner owner, unsigned function, uint32_t pad) {
    pin_owners[pin] = owner;
    REG(SIO_OE_CLR) = 1u << pin;
    gpio_modes[pin] = 0;
    rune_pin_mux(pin, function, pad);
}

static void rune_gpio_configure(unsigned pin, enum gpio_mode mode) {
    uint32_t mask = 1u << pin;
    uint32_t pad = PAD_DEFAULT; // 4 mA drive setting, Schmitt trigger
    check_pin_owner(pin, PIN_FREE);
    REG(SIO_OE_CLR) = mask;
    REG(SIO_OUT_CLR) = mask; // Set the output latch before enabling the driver.
    if (mode != GPIO_OUTPUT) {
        pad |= PAD_INPUT;
        if (mode == GPIO_PULL_UP) pad |= 1u << 3;
        if (mode == GPIO_PULL_DOWN) pad |= 1u << 2;
    }
    rune_pin_mux(pin, 5, pad); // SIO with normal overrides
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

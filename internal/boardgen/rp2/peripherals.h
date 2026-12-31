static void wait_register(uint32_t address, uint32_t mask, uint32_t expected) {
    for (uint32_t retries = 1000000; retries != 0; --retries) {
        if ((REG(address) & mask) == expected) return;
    }
    rune_fault(6);
}

static void release_reset(uint32_t mask) {
    REG(RESETS_BASE + ATOMIC_CLR) = mask;
    wait_register(RESET_DONE, mask, mask);
}

static void reset_peripheral(uint32_t mask) {
    REG(RESETS_BASE + ATOMIC_SET) = mask;
    wait_register(RESET_DONE, mask, 0);
    release_reset(mask);
}

// Use the Pico boards' 12 MHz crystal for clk_ref, clk_sys, and clk_peri.
// Keep the boot-time clock untouched in GPIO-only programs.
static void peripheral_clocks(void) {
    static _Bool ready;
    if (ready) return;
    REG(XOSC_BASE + 0x0c) = 47;
    REG(XOSC_BASE) = 0xfabaa0;
    wait_register(XOSC_BASE + 4u, 1u << 31, 1u << 31);
    REG(CLOCKS_BASE + 0x3c) = 0; // clk_sys <- clk_ref
    wait_register(CLOCKS_BASE + 0x44, 1, 1);
    REG(CLOCKS_BASE + 0x34) = CLK_DIV_ONE;
    REG(CLOCKS_BASE + 0x30) = 2; // clk_ref <- XOSC
    wait_register(CLOCKS_BASE + 0x38, 4, 4);
    REG(CLOCKS_BASE + 0x40) = CLK_DIV_ONE;
    REG(CLOCKS_BASE + 0x48) = 0;
#ifdef RUNE_RP2350
    REG(CLOCKS_BASE + 0x4c) = CLK_DIV_ONE;
#endif
    REG(CLOCKS_BASE + 0x48) = 1u << 11; // clk_peri <- clk_sys
    ready = 1;
}

static void check_mux_pin(unsigned pin, enum pin_owner owner) {
    check_pin_owner(pin, owner);
    if (gpio_modes[pin]) rune_fault(5);
}

static void check_byte(uint32_t value) {
    if (value > 255) rune_fault(7);
}

static _Bool uart_ready;
static void rune_uart_configure(unsigned integer, unsigned fraction) {
    if (uart_ready) rune_fault(5);
    check_mux_pin(UART_TX_PIN, PIN_UART);
    check_mux_pin(UART_RX_PIN, PIN_UART);
    peripheral_clocks();
    reset_peripheral(UART_RESET);
    REG(UART_BASE + 0x24) = integer;
    REG(UART_BASE + 0x28) = fraction;
    REG(UART_BASE + 0x2c) = 0x70; // 8 data bits, FIFO, one stop bit, no parity
    REG(UART_BASE + 0x30) = 0x301; // TXE, RXE, UARTEN
    claim_pin(UART_TX_PIN, PIN_UART, 2, PAD_DEFAULT);
    claim_pin(UART_RX_PIN, PIN_UART, 2, PAD_DEFAULT | PAD_INPUT);
    uart_ready = 1;
}

static void rune_uart_write(uint32_t value) {
    if (!uart_ready) rune_fault(7);
    check_byte(value);
    wait_register(UART_BASE + 0x18, 1u << 5, 0); // TXFF
    REG(UART_BASE) = value;
    wait_register(UART_BASE + 0x18, 1u << 3, 0); // BUSY
}

static int32_t rune_uart_read(void) {
    if (!uart_ready) rune_fault(7);
    if (REG(UART_BASE + 0x18) & (1u << 4)) return -1; // RXFE
    uint32_t data = REG(UART_BASE);
    if (data & 0xf00) rune_fault(7);
    return (int32_t)(data & 255u);
}

static _Bool spi_ready;
static void rune_spi_configure(unsigned prescale, unsigned rate, unsigned mode) {
    if (spi_ready) rune_fault(5);
    check_mux_pin(SPI_RX_PIN, PIN_SPI);
    check_mux_pin(SPI_CS_PIN, PIN_SPI);
    check_mux_pin(SPI_SCK_PIN, PIN_SPI);
    check_mux_pin(SPI_TX_PIN, PIN_SPI);
    peripheral_clocks();
    reset_peripheral(SPI_RESET);
    REG(SPI_BASE + 0x10) = prescale;
    REG(SPI_BASE) = (rate << 8) | ((mode & 2u) << 5) | ((mode & 1u) << 7) | 7u;
    REG(SPI_BASE + 4u) = 2; // SSE, controller mode
    claim_pin(SPI_RX_PIN, PIN_SPI, 1, PAD_DEFAULT | PAD_INPUT);
    claim_pin(SPI_SCK_PIN, PIN_SPI, 1, PAD_DEFAULT);
    claim_pin(SPI_TX_PIN, PIN_SPI, 1, PAD_DEFAULT);
    claim_pin(SPI_CS_PIN, PIN_SPI, 1, PAD_DEFAULT);
    spi_ready = 1;
}

static uint32_t rune_spi_transfer(uint32_t value) {
    if (!spi_ready) rune_fault(7);
    check_byte(value);
    wait_register(SPI_BASE + 0x0c, 2, 2); // TNF
    REG(SPI_BASE + 8u) = value;
    wait_register(SPI_BASE + 0x0c, 4, 4); // RNE
    uint32_t received = REG(SPI_BASE + 8u) & 255u;
    wait_register(SPI_BASE + 0x0c, 16, 0); // BSY
    return received;
}

#define I2C_DATA        (I2C_BASE + 0x10u)
#define I2C_RAW         (I2C_BASE + 0x34u)
#define I2C_ENABLE      (I2C_BASE + 0x6cu)
#define I2C_STATUS      (I2C_BASE + 0x70u)
#define I2C_ENABLED     (I2C_BASE + 0x9cu)
#define I2C_ABORT       (1u << 6)
#define I2C_STOPPED     (1u << 9)
#define I2C_READ        (1u << 8)
#define I2C_STOP        (1u << 9)
#define I2C_RESTART     (1u << 10)

static _Bool i2c_ready;
static void rune_i2c_configure(void) {
    if (i2c_ready) rune_fault(5);
    check_mux_pin(I2C_SDA_PIN, PIN_I2C);
    check_mux_pin(I2C_SCL_PIN, PIN_I2C);
    peripheral_clocks();
    reset_peripheral(I2C_RESET);
    REG(I2C_BASE) = 0x63; // Controller, standard mode, restart, target disabled
    REG(I2C_BASE + 0x14) = 55; // standard-mode SCL high cycles
    REG(I2C_BASE + 0x18) = 65; // standard-mode SCL low cycles
    REG(I2C_BASE + 0x7c) = 4;  // TX SDA hold, about 333 ns at 12 MHz
    claim_pin(I2C_SDA_PIN, PIN_I2C, 3, PAD_DEFAULT | PAD_INPUT);
    claim_pin(I2C_SCL_PIN, PIN_I2C, 3, PAD_DEFAULT | PAD_INPUT);
    i2c_ready = 1;
}

static void i2c_start(uint32_t address) {
    if (!i2c_ready || address < 8 || address > 0x77) rune_fault(7);
    wait_register(I2C_STATUS, 1u << 5, 0); // wait for the previous STOP to finish
    REG(I2C_ENABLE) = 0;
    wait_register(I2C_ENABLED, 1, 0);
    REG(I2C_BASE + 4u) = address;
    (void)REG(I2C_BASE + 0x54u); // clear abort
    (void)REG(I2C_BASE + 0x60u); // clear STOP latch
    REG(I2C_ENABLE) = 1;
    wait_register(I2C_ENABLED, 1, 1);
}

static _Bool i2c_finish(void) {
    for (uint32_t retries = 1000000; retries != 0; --retries) {
        uint32_t status = REG(I2C_RAW);
        if (status & I2C_ABORT) {
            (void)REG(I2C_BASE + 0x54u);
            wait_register(I2C_STATUS, 1u << 5, 0);
            return 0;
        }
        if (status & I2C_STOPPED) {
            (void)REG(I2C_BASE + 0x60u);
            return 1;
        }
    }
    rune_fault(6);
}

static _Bool rune_i2c_write(uint32_t address, uint32_t value) {
    check_byte(value);
    i2c_start(address);
    REG(I2C_DATA) = value | I2C_STOP;
    return i2c_finish();
}

static int32_t rune_i2c_read(uint32_t address) {
    i2c_start(address);
    REG(I2C_DATA) = I2C_READ | I2C_STOP;
    if (!i2c_finish()) return -1;
    wait_register(I2C_STATUS, 8, 8); // RFNE
    return (int32_t)(REG(I2C_DATA) & 255u);
}

static int32_t rune_i2c_read_register(uint32_t address, uint32_t index) {
    check_byte(index);
    i2c_start(address);
    REG(I2C_DATA) = index;
    REG(I2C_DATA) = I2C_RESTART | I2C_READ | I2C_STOP;
    if (!i2c_finish()) return -1;
    wait_register(I2C_STATUS, 8, 8);
    return (int32_t)(REG(I2C_DATA) & 255u);
}

static uint8_t pwm_pin[8]; // pin + 1, zero means this slice is free
static uint16_t pwm_period[8];

static void rune_pwm_configure(unsigned pin, unsigned divisor, unsigned period) {
    unsigned slice = (pin >> 1) & 7u;
    if (pwm_pin[slice] && pwm_pin[slice] != pin + 1) rune_fault(5);
    check_mux_pin(pin, PIN_PWM);
    peripheral_clocks();
    release_reset(PWM_RESET);
    uint32_t base = PWM_BASE + slice * 0x14u;
    REG(base) = 0; // stop while configuring
    REG(base + 4u) = divisor << 4;
    REG(base + 8u) = 0; // reset counter
    REG(base + 0x0cu) = 0; // both compare levels start low
    REG(base + 0x10u) = period - 1u;
    claim_pin(pin, PIN_PWM, 4, PAD_DEFAULT);
    pwm_pin[slice] = pin + 1;
    pwm_period[slice] = period;
    REG(base) = 1;
}

static void rune_pwm_write(unsigned pin, uint32_t level) {
    unsigned slice = (pin >> 1) & 7u;
    if (pwm_pin[slice] != pin + 1 || level > pwm_period[slice]) rune_fault(7);
    REG(PWM_BASE + slice * 0x14u + 0x0cu) = level << ((pin & 1u) * 16u);
}

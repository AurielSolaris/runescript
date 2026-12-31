#define NVIC_ISER 0xe000e100u
#define NVIC_ICPR 0xe000e280u
#define EDGE_BITS 0xccccccccu

static volatile uint32_t irq_events[4];
static _Bool irq_started;

static void irq_lock(void) { __asm__ volatile("cpsid i" ::: "memory"); }
static void irq_unlock(void) { __asm__ volatile("cpsie i" ::: "memory"); }

static void rune_gpio_irq(void) {
    for (unsigned bank = 0; bank < 4; ++bank) {
        uint32_t edges = REG(IO_BANK0 + IO_INTS + bank * 4u) & EDGE_BITS;
        if (edges) {
            REG(IO_BANK0 + IO_RAW + bank * 4u) = edges;
            irq_events[bank] |= edges;
        }
    }
}

// Board firmware owns core 0 and enables only this NVIC line.
static void rune_irq_watch(unsigned pin, unsigned edges) {
    check_pin_owner(pin, PIN_IRQ);
    if (!gpio_modes[pin] || gpio_modes[pin] == GPIO_OUTPUT + 1) rune_fault(7);
    unsigned bank = pin >> 3;
    unsigned shift = (pin & 7u) * 4u;
    irq_lock();
    if (!irq_started) {
        for (unsigned i = 0; i < 4; ++i) REG(IO_BANK0 + IO_INTE + i * 4u) = 0;
        REG(NVIC_ICPR) = 1u << IO_IRQ;
        REG(NVIC_ISER) = 1u << IO_IRQ;
        irq_started = 1;
    }
    uint32_t mask = 12u << shift;
    REG(IO_BANK0 + IO_INTE + bank * 4u + ATOMIC_CLR) = mask;
    REG(IO_BANK0 + IO_RAW + bank * 4u) = mask;
    irq_events[bank] &= ~mask;
    pin_owners[pin] = PIN_IRQ;
    REG(IO_BANK0 + IO_INTE + bank * 4u + ATOMIC_SET) = edges << shift;
    irq_unlock();
}

static void rune_irq_unwatch(unsigned pin) {
    if (pin_owners[pin] != PIN_IRQ) rune_fault(7);
    unsigned bank = pin >> 3;
    uint32_t mask = 12u << ((pin & 7u) * 4u);
    irq_lock();
    REG(IO_BANK0 + IO_INTE + bank * 4u + ATOMIC_CLR) = mask;
    REG(IO_BANK0 + IO_RAW + bank * 4u) = mask;
    irq_events[bank] &= ~mask;
    pin_owners[pin] = PIN_FREE;
    irq_unlock();
}

static uint32_t rune_irq_take(unsigned pin) {
    if (pin_owners[pin] != PIN_IRQ) rune_fault(7);
    unsigned bank = pin >> 3;
    unsigned shift = (pin & 7u) * 4u;
    irq_lock();
    uint32_t events = (irq_events[bank] >> shift) & 12u;
    irq_events[bank] &= ~(12u << shift);
    irq_unlock();
    return events;
}

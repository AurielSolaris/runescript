#include <stdint.h>

#define REG(address) (*(volatile uint32_t *)(address))
#define RESETS_CLR     0x4000f000u
#define RESET_DONE     0x4000c008u
#define GPIO_RESETS    ((1u << 5) | (1u << 8))

volatile uint32_t rune_fault_code;

__attribute__((noreturn)) static void rune_halt(void) {
    for (;;) __asm__ volatile("wfi");
}

__attribute__((noreturn)) static void rune_fault(uint32_t code) {
    rune_fault_code = code;
    rune_halt();
}

/* GPIO_RUNTIME */

static void rune_spin(uint32_t count) {
    while (count--) __asm__ volatile("nop");
}

extern uint32_t __stack_top;
extern uint8_t __bss_start, __bss_end;
static int32_t rune_main(void);

__attribute__((noreturn)) static void rune_exception(void) {
    rune_fault(4);
}

__attribute__((used, noreturn)) static void rune_start(void) {
    for (uintptr_t p = (uintptr_t)&__bss_start; p < (uintptr_t)&__bss_end; ++p)
        *(volatile uint8_t *)p = 0;
    REG(RESETS_CLR) = GPIO_RESETS;
    while ((REG(RESET_DONE) & GPIO_RESETS) != GPIO_RESETS) { }
    (void)rune_main();
    rune_halt();
}

__attribute__((naked, noreturn)) void rune_reset(void) {
    __asm__ volatile(
        "cpsid i\n"
        "ldr r0, =__stack_top\n"
        "msr msp, r0\n"
        "ldr r0, =0xe000ed08\n" // ARM Cortex-M VTOR
        "ldr r1, =rune_vectors\n"
        "str r1, [r0]\n"
        "dsb\n"
        "isb\n"
        "ldr r0, =rune_start\n"
        "bx r0\n"
        ".ltorg\n");
}

__attribute__((section(".vectors"), used))
const uintptr_t rune_vectors[48] = {
    [0] = (uintptr_t)&__stack_top,
    [1] = (uintptr_t)rune_reset,
    [2 ... 47] = (uintptr_t)rune_exception,
};

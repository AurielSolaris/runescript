ENTRY(rune_reset)

MEMORY {
    SRAM (rwx) : ORIGIN = SRAM_ORIGIN, LENGTH = SRAM_LENGTH
}

__stack_top = ORIGIN(SRAM) + LENGTH(SRAM);
__stack_limit = __stack_top - STACK_LENGTH;

SECTIONS {
    .vectors : { KEEP(*(.vectors)) } > SRAM
    .text : { *(.text .text.*) *(.rodata .rodata.*) } > SRAM
    .ARM.exidx : { *(.ARM.exidx*) } > SRAM
    .data : { *(.data .data.*) } > SRAM
    .bss (NOLOAD) : {
        __bss_start = .;
        *(.bss .bss.*) *(COMMON)
        __bss_end = .;
    } > SRAM
    ASSERT(__bss_end <= __stack_limit, "firmware exceeds SRAM available below the reserved stack")
}

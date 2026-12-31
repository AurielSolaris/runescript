// Register addresses and fields from the RP2040 and RP2350 datasheets.
// The peripheral register layouts below are shared by the two chips.
#ifdef RUNE_RP2350
#define CLOCKS_BASE   0x40010000u
#define RESETS_BASE   0x40020000u
#define IO_BANK0      0x40028000u
#define PADS_BANK0    0x40038000u
#define XOSC_BASE     0x40048000u
#define UART_BASE     0x40070000u
#define SPI_BASE      0x40080000u
#define I2C_BASE      0x40090000u
#define PWM_BASE      0x400a8000u
#define GPIO_RESETS   ((1u << 6) | (1u << 9))
#define UART_RESET    (1u << 26)
#define SPI_RESET     (1u << 18)
#define I2C_RESET     (1u << 4)
#define PWM_RESET     (1u << 16)
#define SIO_OUT_SET   0xd0000018u
#define SIO_OUT_CLR   0xd0000020u
#define SIO_OE_SET    0xd0000038u
#define SIO_OE_CLR    0xd0000040u
#define CLK_DIV_ONE   (1u << 16)
#define PAD_ISOLATE   (1u << 8)
#define IO_RAW        0x230u
#define IO_INTE       0x248u
#define IO_INTS       0x278u
#define IO_IRQ        21
#define VECTOR_COUNT  68
#else
#define CLOCKS_BASE   0x40008000u
#define RESETS_BASE   0x4000c000u
#define IO_BANK0      0x40014000u
#define PADS_BANK0    0x4001c000u
#define XOSC_BASE     0x40024000u
#define UART_BASE     0x40034000u
#define SPI_BASE      0x4003c000u
#define I2C_BASE      0x40044000u
#define PWM_BASE      0x40050000u
#define GPIO_RESETS   ((1u << 5) | (1u << 8))
#define UART_RESET    (1u << 22)
#define SPI_RESET     (1u << 16)
#define I2C_RESET     (1u << 3)
#define PWM_RESET     (1u << 14)
#define SIO_OUT_SET   0xd0000014u
#define SIO_OUT_CLR   0xd0000018u
#define SIO_OE_SET    0xd0000024u
#define SIO_OE_CLR    0xd0000028u
#define CLK_DIV_ONE   (1u << 8)
#define PAD_ISOLATE   0u
#define IO_RAW        0xf0u
#define IO_INTE       0x100u
#define IO_INTS       0x120u
#define IO_IRQ        13
#define VECTOR_COUNT  48
#endif
#define SIO_IN        0xd0000004u
#define RESET_DONE    (RESETS_BASE + 8u)
#define ATOMIC_SET    0x2000u
#define ATOMIC_CLR    0x3000u
#define PAD_INPUT     (1u << 6)
#define PAD_DEFAULT   ((1u << 4) | (1u << 1))

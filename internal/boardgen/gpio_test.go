package boardgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRP2040GPIORegisterModel(t *testing.T) {
	const harness = `
#include <assert.h>
#include <setjmp.h>
#include <stdint.h>

static unsigned count;
static uint32_t input;
static struct { unsigned address; uint32_t value; } log[64];
static jmp_buf fault;
static volatile uint32_t *mock_reg(unsigned address) {
    assert(count < 64);
    log[count].address = address;
    log[count].value = input;
    return &log[count++].value;
}
#define REG(address) (*mock_reg(address))
static _Noreturn void rune_fault(uint32_t code) { longjmp(fault, code); }
`
	const assertions = `
static void expect(unsigned index, unsigned address, uint32_t value) {
    assert(index < count);
    assert(log[index].address == address);
    assert(log[index].value == value);
}
int main(void) {
    int code = setjmp(fault);
    if (!code) { rune_gpio_write(25, 1); assert(0); }
    assert(code == 2 && count == 0);

    rune_gpio_configure(25, GPIO_OUTPUT);
    assert(count == 5);
    expect(0, 0xd0000028u, 1u << 25);
    expect(1, 0xd0000018u, 1u << 25);
    expect(2, 0x4001c068u, 0x12);
    expect(3, 0x400140ccu, 5);
    expect(4, 0xd0000024u, 1u << 25);
    rune_gpio_write(25, 1);
    rune_gpio_write(25, 0);
    expect(5, 0xd0000014u, 1u << 25);
    expect(6, 0xd0000018u, 1u << 25);

    code = setjmp(fault);
    if (!code) { rune_gpio_read(25); assert(0); }
    assert(code == 3 && count == 7);

    rune_gpio_configure(0, GPIO_PULL_UP);
    assert(count == 11);
    expect(9, 0x4001c004u, 0x5a);
    input = 1;
    assert(rune_gpio_read(0));
    expect(11, 0xd0000004u, 1);
    input = 0;
    assert(!rune_gpio_read(0));
    expect(12, 0xd0000004u, 0);

    rune_gpio_configure(0, GPIO_PULL_DOWN);
    expect(15, 0x4001c004u, 0x56);
    rune_gpio_configure(0, GPIO_INPUT);
    expect(19, 0x4001c004u, 0x52);

    unsigned before = count;
    code = setjmp(fault);
    if (!code) { rune_gpio_write(0, 1); assert(0); }
    assert(code == 2 && count == before);
    return 0;
}
`
	runRegisterModel(t, harness+rp2Registers+rp2GPIO+assertions)
}

func runRegisterModel(t *testing.T, source string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("register model requires a Unix host C toolchain")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("register model requires a host C compiler")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "gpio.c")
	prog := filepath.Join(dir, "gpio-model")
	if err := os.WriteFile(src, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(clang, "-std=c11", "-O2", src, "-o", prog).CombinedOutput(); err != nil {
		t.Fatalf("compile register model: %v\n%s", err, out)
	}
	if out, err := exec.Command(prog).CombinedOutput(); err != nil {
		t.Fatalf("register model: %v\n%s", err, out)
	}
}

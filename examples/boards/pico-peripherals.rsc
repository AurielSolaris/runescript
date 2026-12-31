package examples.boards;

use "std:gpio";
use "std:interrupts";
use "std:pwm";
use "std:uart";

protected int main() {
    gpio.configure(2, gpio.pullUp);
    interrupts.watch(2, interrupts.falling);
    pwm.configure(8, 12, 1000);
    uart.configure(115200);

    bool active = false;
    while (true) {
        if (interrupts.take(2) != 0) {
            active = !active;
            if (active) {
                pwm.write(8, 500);
                uart.write(49);
            } else {
                pwm.write(8, 0);
                uart.write(48);
            }
        }
    }
    return 0;
}

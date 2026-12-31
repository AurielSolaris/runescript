package examples.boards;

use "std:boards";
use "std:gpio";

private void blink() {
    gpio.write(gpio.led(), true);
    boards.spin(1000000);
    gpio.write(gpio.led(), false);
    boards.spin(1000000);
}

protected int main() {
    boards.compile("pico");
    gpio.autoconf();
    while (true) {
        blink();
    }
    return 0;
}

package examples;

private int parsed() __C__x86_64 {
    #include <stdlib.h>
    return (int32_t)strtol("321", NULL, 10);
} __C__x86 {
    #include <stdlib.h>
    return (int32_t)strtol("321", NULL, 10);
};

protected int main() {
    trace(parsed());
    return 0;
}

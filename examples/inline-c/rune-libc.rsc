package examples;

private void writeText() __C__x86_64 {
    #include <runescript/rune.h>
    char text[] = "ab}cd\n";
    /* Ignore this unmatched brace: { */
    rune_memmove(text, text + 1, rune_strlen(text));
    rune_write(RUNE_STDOUT, text, rune_strlen(text));
} __C__x86 {
    #include <runescript/rune.h>
    char text[] = "ab}cd\n";
    /* Ignore this unmatched brace: { */
    rune_memmove(text, text + 1, rune_strlen(text));
    rune_write(RUNE_STDOUT, text, rune_strlen(text));
};

protected int main() {
    writeText();
    return 0;
}

package sample;
use "std:string";
protected int main() {
    string.Cut parts = string.cut("café:tea", ":");
    trace(parts.before, parts.after, parts.found, string.cut("café", ":").found);
    string.Builder b = string.builder();
    string.writeString(b, "café");
    string.writeString(b, "!");
    trace(string.builderString(b), string.builderLen(b));
    string.resetBuilder(b);
    trace(string.builderLen(b));
    string.Replacer words = string.replacer(["a", "x", "ab", "y", "", "-"]);
    trace(string.replaceWith(words, "abé"));
    try {
        string.Replacer invalid = string.replacer(["odd"]);
        trace(string.replaceWith(invalid, "odd"));
    } catch (ArgumentError e) {
        trace(e.message);
    }
    return 0;
}

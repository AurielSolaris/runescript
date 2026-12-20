package app;
use "contracts" as api;

public class Label implements api.Drawable<string> {
    public string draw(string value) { return "label " + value; }
}

protected int main() {
    api.Drawable<string> label = new Label();
    string(api.Drawable<string>, string) draw =
        (api.Drawable<string> item, string value) => item.draw(value);
    trace(draw(label, "ok"), api.Drawable<int>.null.isNull);
    return 0;
}

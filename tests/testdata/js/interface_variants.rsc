package variants;

public interface Drawable<int> {
    string draw(int value);
}

public interface Drawable<string> {
    public string draw(string value);
}

public interface Resettable<bool> {
    void reset(bool value);
}

public class Box implements Drawable<int>, Resettable<bool> {
    public string draw(int value) { return "box " + (string) value; }
    public void reset(bool value) { trace("reset", value); }
}

public class Fancy extends Box {
    public override string draw(int value) { return "fancy " + (string) value; }
}

public class Button implements Drawable<int> {
    public string draw(int value) { return "button " + (string) value; }
}

public class Text implements Drawable<string> {
    public string draw(string value) { return "text: " + value; }
}

public Drawable<int> make() { return new Fancy(); }

protected int main() {
    Array<Drawable<int>> drawables = [make(), new Button()];
    for each (Drawable<int> d in drawables) {
        trace(d.draw(7));
    }
    Drawable<string> text = new Text();
    trace(text.draw("hello"));
    Box box = new Box();
    Resettable<bool> control = box;
    control.reset(true);
    Drawable<int> drawable = box;
    trace(drawable == box, Drawable<int>.null.isNull);
    return 0;
}

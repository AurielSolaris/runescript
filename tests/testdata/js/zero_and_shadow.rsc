// Typed nulls and shadowing in nested blocks.
package tests.js;

use "std:json";

public struct Point {
    int x;
    int y;
}

public class Holder {
    public Point point;
    public int count;
}

public int identity(int n) {
    return n;
}

protected int main() {
    int n;
    trace(n.isNull, n == int.null);
    n = 0;
    trace(n.isNull, n);
    n = 5;
    trace(n.isNull, n);
    n = int.null;
    trace(identity(n).isNull, n != 0);

    float32 ratio;
    char ch;
    bool ready = false;
    string name = "";
    trace(ratio, ch, ready.isNull, name.isNull);
    trace(Array<Array<int>>.null.isNull, [int.null, 0][0].isNull);
    trace(int(int).null.isNull, Error.null.isNull, json.Value.null.isNull);
    json.Value v;
    trace(v.isNull, json.nullValue().isNull, json.isNull(json.nullValue()));

    Point p;
    Holder h = new Holder();
    trace(p.isNull, h.point.isNull, h.count.isNull);
    h.count = 0;
    h.point = Point{x: int.null, y: 0};
    trace(h.count.isNull, h.point, h.point == Point{x: int.null, y: 0});
    trace(p == Point.null, p != h.point);

    try {
        n++;
    } catch (TypeError e) {
        trace(e.name, e.errorID);
    }
    try {
        trace(p.x);
    } catch (TypeError e) {
        trace(e.message);
    }

    try {
        Array<int>.null.push(1);
    } catch (TypeError e) {
        trace(e.errorID);
    }
    try {
        void().null();
    } catch (TypeError e) {
        trace(e.errorID);
    }

    for (int n = 0; n < 3; n++) {
        trace("n", n);
    }

    int x = 1;
    if (true) {
        int x = x + 10;   // the initializer reads the outer x
        trace("inner", x);
        if (x > 0) {
            string x = "deepest";
            trace(x);
        }
        x += 1;
        trace("inner again", x);
    }
    trace("outer", x);
    int(int) add = (int x) => x + 100;
    trace(add(x));
    return 0;
}

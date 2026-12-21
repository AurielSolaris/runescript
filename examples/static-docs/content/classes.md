---
section: "Guide"
title: "Classes"
summary: "inheritance, concrete interfaces, static members, bound methods, and accessors"
order: 24
source: "docs/guide/24-classes.md"
description: "Classes — inheritance, concrete interfaces, static members, bound methods, and accessors"
---

A class describes objects: values with named fields that methods can read
and change. Unlike a [struct](structs.html), an object is a reference.
Assigning it or passing it to a function shares the same object, so a
change made through one name is seen through every other.

```runescript
package main;

public class Counter {
    private int count;

    public Counter(int start) {
        this.count = start;
    }

    public void add(int n) {
        this.count += n;
    }

    public int value() {
        return this.count;
    }
}

protected int main() {
    Counter a = new Counter(1);
    Counter b = a;          // the same object
    b.add(2);
    trace(a.value());       // 3
    trace(a == b, a);       // true [object Counter]
    return 0;
}
```

A class can extend one base class. Constructors initialize the base first,
and a call through a base reference uses the object’s actual implementation.

## Declaring a class

A class is declared at the top level of a file with an access modifier,
like a struct or a function. Every member also starts with one:

- a **field**, `public int x;` or, with an initial value, `public int x = 1;`
- a **method**, written like a function: `public int area() { ... }`
- the **constructor**, named after the class and without a result type:
  `public Point(int x, int y) { ... }`

```runescript
package main;

public class Rect {
    public int width;
    public int height = 1;
    private string label = "rect";

    public Rect(int width) {
        this.width = width;
    }

    public int area() {
        return this.width * this.height;
    }

    public string describe() {
        return $"{this.label} {this.width}x{this.height}";
    }
}

protected int main() {
    Rect r = new Rect(4);
    r.height = 3;
    trace(r.area(), r.describe());   // 12 rect 4x3
    return 0;
}
```

The modifiers mean what they mean everywhere else: `public` members can be
used everywhere, `protected` ones only in the class's package, and
`private` ones only in the class's file. So a function in the same file as
a class may use the class's private members; a file of another package
sees only the public ones.

A class has at most one constructor; methods and constructors cannot be
overloaded. A class without a constructor gets one that takes no
arguments and is as visible as the class. Fields and methods share one
set of names, so a field and a method can't have the same name.

## `this`

Inside a method or the constructor, `this` is the object the method was
called on. It is required: a field is always `this.x`, and a method of the
same object is always `this.m()`. A bare `x` is only ever a local variable
or a parameter, so a parameter may have the same name as a field:

```runescript
package main;

public class Player {
    public string name;
    public int score = 0;

    public Player(string name) {
        this.name = name;
    }

    public void win(int points) {
        this.score += points;
        this.announce();
    }

    private void announce() {
        trace(this.name, "has", this.score);
    }
}

protected int main() {
    Player p = new Player("Ada");
    p.win(10);   // Ada has 10
    p.win(5);    // Ada has 15
    return 0;
}
```

Nested functions and lambdas don't capture anything from the function
around them, and that includes `this`: pass the object as a parameter
instead.

## Creating objects

`new Name(arguments)` creates an object. First every field gets its
initial value in declaration order. Fields with an initializer use it,
and other fields start at their typed null. Then the
constructor's body runs. A field's initializer can't use `this`, and a
bare `return;` in the constructor ends it early, with the object as it is.

The constructor can assign values to fields before they are used.

```runescript
package main;

public class Point {
    public int x;
    public int y;

    public Point(int x, int y) {
        this.x = x;
        this.y = y;
    }
}

public class Segment {
    public Point from;            // set at the start of the constructor
    public Point to;
    public string name = "segment";

    public Segment(Point a, Point b) {
        this.from = a;
        this.to = b;
        trace(this.name, this.from.x, this.to.x);
    }
}

protected int main() {
    Segment s = new Segment(new Point(0, 0), new Point(5, 2));   // segment 0 5
    s.to.x = 7;
    trace(s.to.x);                                               // 7
    return 0;
}
```

A declaration such as `Point p;` starts at `Point.null`. Check
`p.isNull` before accessing fields or calling methods when the object
may be absent.

## References

Since objects are references, a function can change the object it is
given, and arrays of objects hold the objects themselves, not copies:

```runescript
package main;

public class Item {
    public string name;
    public int count = 0;

    public Item(string name) {
        this.name = name;
    }
}

public void restock(Item item) {
    item.count += 10;   // changes the caller's object
}

protected int main() {
    Item apples = new Item("apples");
    Array<Item> shelf = [apples, new Item("pears")];
    restock(apples);
    shelf[1].count = 3;
    for each (Item i in shelf) {
        trace(i.name, i.count);   // apples 10, then pears 3
    }
    trace(shelf.indexOf(apples));  // 0
    return 0;
}
```

`==` and `!=` compare identity: two objects are equal only if they are the
same object, even when every field matches. `indexOf` and `contains` on an
array of objects look for that same object. Objects can't be ordered with
`<`, so `sort()` on an array of objects needs a function:
`items.sort((Item a, Item b) => a.count < b.count)`.

A struct may hold an object, and an object may hold a struct. The struct
is still a value and the object still a reference: copying the struct
copies its fields, and the copy holds the same object.

## Inheritance

The VM, JavaScript, and NASM targets support single inheritance. Use `extends` to name the
base class and `override` after a method’s access modifier to replace an
accessible inherited method. A class has one direct base. Inheritance chains
can span any number of classes and cannot contain cycles.

```runescript
package main;

public class Entity {
    protected int id;

    public Entity(int id) {
        this.id = id;
    }

    public string kind() {
        return "entity";
    }
}

public class Actor extends Entity {
    public Actor(int id) {
        super(id);
    }

    public override string kind() {
        return super.kind() + "/actor";
    }
}

protected int main() {
    Entity entity = new Actor(7);
    trace(entity.kind());  // entity/actor
    return 0;
}
```

A value of a derived class can be assigned, passed, or returned as any of its
base types. It stays the same object. Virtual calls, including calls from a
base method, use the most-derived override. `super.method(...)` calls the
implementation found through the direct base.

If written, `super(...)` must be the first statement in a constructor.
The arguments can use constructor parameters, but the receiver is unavailable
while those arguments are evaluated. Omitting `super(...)` requires an
accessible no-argument base constructor. Field initializers and the constructor
body run after the base constructor. Fields belonging to a derived class still
hold their typed null values while the base constructor runs.

Overrides keep the same parameter and return types and may widen visibility.
Private methods cannot be overridden. Visibility still follows RuneScript’s
file and package rules. A derived class cannot redeclare an inherited field.

## Concrete interface variants

Interfaces let unrelated classes provide the same behavior. Every interface
declaration names one concrete selector, such as `Drawable<int>`. Declare
`Drawable<string>` separately if you need it. A declaration introduces no
type parameters, and a use must match a declared variant.

```runescript
package main;

public interface Drawable<int> {
    string draw(int value);
}

public interface Drawable<string> {
    string draw(string value);
}

public class Tile implements Drawable<int> {
    public string draw(int value) {
        return "tile " + (string) value;
    }
}

public class Label implements Drawable<string> {
    public string draw(string value) {
        return "label: " + value;
    }
}

protected int main() {
    Drawable<int> tile = new Tile();
    Drawable<string> label = new Label();
    trace(tile.draw(7), label.draw("ready"));
    return 0;
}
```

A class opts in with `implements`. Each required method must be public and
match the declared parameter and return types exactly. A class can implement
multiple variants when its methods satisfy each contract, and derived classes
inherit the contracts of their bases. Calls through interface references use
the concrete object's methods and preserve its identity.

The VM, JavaScript, and NASM targets support variant declarations and calls.
Interface types can be fields, parameters, results, and array elements.
Use `Drawable<int>.null` for a typed null. Classes implement contracts
in this version. Structs retain their value semantics.

## Showing objects

`trace` shows an object as `[object Name]`, as ActionScript 3 does. To
show its contents, write a method that returns a string. An object can't
be put in an interpolated string or converted with `(string)`.

## Static members, properties, and method values

Declare shared state and methods with `static` after the access modifier.
Read or write a static field through the class name. A static field
initializes on its first read or write and is shared by the class and
its subclasses.

```runescript
package demo;

public class Counter {
    private int amount = 0;
    public static int created = 0;

    public Counter() { Counter.created += 1; }
    public static int total() { return Counter.created; }

    public int get value() { return this.amount; }
    public void set value(int n) { this.amount = n; }
    public int add(int n) { return this.value + n; }
}

protected int main() {
    Counter counter = new Counter();
    counter.value = 5;
    int(int) add = counter.add;
    int() total = Counter.total;
    trace(add(3), total()); // 8 1
    return 0;
}
```

A getter takes no arguments and returns the property type. A setter
takes one argument of that type and returns `void`. Declare just a
getter for a read-only property. Compound assignments call the getter
then the setter. Accessors follow member visibility and override rules
and may also be static.

A method value binds its receiver when assigned. Class and interface
method values still dispatch to the concrete implementation. A struct
method value captures the struct's value at the time of selection.

## Not yet available

- Abstract classes and interface inheritance.
- Classes declared inside other classes or inside functions.
- Operator overloading and generic classes.

---
section: "Guide"
title: "Typed nulls, concrete types, and generics"
summary: "how each type represents absence and how to check it"
order: 17
source: "docs/guide/17-typed-nulls.md"
description: "Typed nulls, concrete types, and generics — how each type represents absence and how to check it"
---

Null is part of each value type. For example, `int.null` is an `int`
that represents an absent integer. Write `int.null`, `string.null`,
or `Array<int>.null` to represent absence, and check a value with the
read-only boolean property `value.isNull`. A declaration such as `int n;`
starts at `int.null`. Zero, false, an empty string, and an empty array are
all present values.

```runescript
package main;

protected int main() {
    int count;
    trace(count.isNull);        // true
    count = 0;
    trace(count.isNull, count); // false 0
    count = int.null;
    trace(count.isNull);        // true
    return 0;
}
```

When updating older code, give counters and arrays their intended initial
values explicitly. Use `int count = 0;` and `Array<int> items = [];` to start
with a present zero or empty array.

A function can return a typed null when a search finds nothing. Here,
the first match has index zero, so it is still a present result.

```runescript
package main;

public int find(Array<string> names, string wanted) {
    for (int i = 0; i < names.length; i++) {
        if (names[i] == wanted) {
            return i;
        }
    }
    return int.null;
}

protected int main() {
    Array<string> names = ["Ada", "Grace"];
    int index = find(names, "Ada");
    if (!index.isNull) {
        trace(names[index]); // Ada
    }
    trace(find(names, "Lin").isNull); // true
    return 0;
}
```

Arithmetic, indexing, calling a function value, and other operations that
need a concrete value raise a catchable `TypeError` (`ASX-RUN-013`) if
the operand is null. Assignment, passing arguments to RuneScript
functions, and returning values preserve null and the declared type.
Operators such as `==` keep their existing type restrictions.

RuneScript uses concrete types for every variable, parameter, and result.
Use the type-qualified form `Type.null` for absence and write functions
for the concrete types they accept. Built-in collection and browser types take type arguments, for example
`Array<int>`, `Set<string>`, and `Signal<bool>`. Concrete interface variants
such as `Drawable<int>` are declared individually. See [classes and
interfaces](classes.html). NASM has [limits on nullable integers](native-compilation.html#supported-language-features).

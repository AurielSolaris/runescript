---
section: "Guide"
title: "Sets with Set<T>"
summary: "Membership, iteration, and duplicate errors."
order: 45
source: "docs/guide/sets.md"
description: "Sets with Set<T> — Membership, iteration, and duplicate errors."
---

A set stores unique values of one type. Use `[]` for an empty set or list
the initial values in brackets. The declared type tells RuneScript whether
the brackets create a set or an array.

```runescript
package main;

protected int main() {
    Set<int> seen = [];
    seen.append(4);
    trace(seen.contains(4), seen.contains(9)); // true false

    Set<string> names = ["Ada", "Grace"];
    trace(names.contains("Ada")); // true

    try {
        names.append("Ada");
    } catch (Error error) {
        trace(error.message); // duplicate value in set
    }
    return 0;
}
```

| Operation | Result |
| --- | --- |
| `values.append(value)` | Inserts the value. A duplicate raises a catchable `Error` (ASX-RUN-014) and leaves the set unchanged. |
| `values.contains(value)` | Returns a `bool` indicating whether the value is present. |

Set elements can be integers, floats, booleans, strings, or chars. The
compiler checks the element type in literals and method calls, so
`seen.append("4")` is a type error for a `Set<int>`. A null element raises
a `TypeError` at runtime. Duplicate values in a set literal also raise
`Error`. For floating point elements, both signs of zero count as one
value, and all NaNs count as one value.

Sets are mutable references, like arrays. Assigning a set to another
variable or passing it to a function shares the same collection. Sets
have membership lookup through `contains`. Use an array for positional
indexing.

Sets work in the VM and in generated JavaScript. Native builds support
sets whose element types the native backend can emit. See the
[duplicate detection example](https://github.com/AurielSolaris/runescript/blob/main/examples/leetcode/contains-duplicate-set.rsc)
for `contains` and `append` in a loop.

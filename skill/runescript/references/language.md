# Language and modules

Use this reference for porting source and reviewing semantics. For build commands and target differences, see [targets](targets.md).

## Program and package layout

```rsc
package app;
use "std:process";

private int twice(int value) {
    return value * 2;
}

protected int main() {
    Array<string> args = process.args();
    if (args.length == 0) {
        trace(twice(21));
    } else {
        trace(twice((int) args[0]));
    }
    return 0;
}
```

- Declare `package` first. Use UTF-8 source. Source convention is `.rsc`. Each directory module file with extension `.rsm` must declare the expected package and its own version, such as `public semver version = 1.2.0;` after imports. Optional `author` and `license` metadata use public strings.
- `use "std:string";` selects a built-in. `use "org.geom";` loads direct `.rsm` files from `org/geom/`. `use "./util.rsc";` explicitly loads one file. Relative paths and module directories resolve against the invocation's import root, including transitive uses.
- Package qualifiers default to the package's last segment. Alias with `use "./util.rsc" as util;` when required. Qualifiers are per file. Same-package members resolve unqualified once their files have been loaded. Only one top-level entry named `main` is permitted even across distinct loaded packages.
- A top-level function needs `public`, `protected`, or `private` and an explicit result type. These mean across packages, within the package, and within the file respectively. A public function in a different package is called through a qualifier. Read arguments with `process.args()` instead of declaring entry parameters.
- Use `//` or `/* */`, semicolons for simple statements, and braces for function and control-flow bodies. Ordinary standalone blocks are unsupported. Top-level functions are available before declaration. Nested functions enter scope at their declaration, and a prototype such as `private bool odd(int n);` provides a forward declaration for mutual recursion.

## Select types deliberately

| Use | RuneScript behavior |
| --- | --- |
| General integer | `int` and `sint` are aliases. `uint` is unsigned. Variables use 32-bit ranges and intermediate arithmetic can widen. |
| Exact-width integer | `int8`, `int16`, `int32`, `int64` and the matching `uint*` types are distinct. `int32` and `int` remain distinct. |
| Floating point | `float32`, `float64`, and general `float` are distinct. General `float` can widen. Choose fixed precision where reproducibility or a library signature requires it. |
| Text | `char` is one Unicode scalar written with single quotes, `string` is UTF-8 text in double quotes, and `$"value {n}"` interpolates. |
| Absence | `int count;` starts as `int.null`. Use `count.isNull` or return `Type.null` intentionally. `0`, `false`, `""`, and `[]` are present values. |
| Callbacks | `int(int, int)` means a function returning `int` and taking two `int` values. Use a function name as a value, or a typed lambda such as `(int n) => n + 1`. |

- Literals may be contextualized by a declaration or parameter. Concrete values do not implicitly change signedness, width, or numeric category. Use `(int64) value`, `(float64) size`, or `(string) value` explicitly. A cast performs a conversion with defined checks. Guard out-of-range or invalid input at the relevant boundary.
- Fixed-width arithmetic checks overflow. Do arithmetic in an intentionally wider type if the intermediate requires it. No wrapping occurs by default. Binary bit operations use compatible integer types and shifts check the shift count. See the target matrix before using bitwise operations in a native build.
- There is no truthiness. Conditions use `bool`. Comparisons, arithmetic, indexing, and calls can throw on null operands as appropriate. Null can pass through a RuneScript argument or return when it has the declared type.
- Assignment to a parameter is rejected. Assign it to a new local before mutating its value. Passing an array or class reference still permits mutation through the shared reference.
- Ordinary nested functions and lambdas have their own local scope. Pass captured values as arguments or store state in an object. Browser component scopes permit specific reactive objects to be captured, as covered in [web](web.md).
- Use `return;` in a void function. A non-void function must return on every path or terminate with a throw. A loop alone does not satisfy the checker.

## Collections and objects

- `Array<T> a = [];` creates a present empty array. `a.length` is a property. Indices are zero-based and bounds-checked. Use `for each (T item in a)` with the exact element type. This evaluates the array once but reads its live length each iteration. For bulk mutations, use a controlled index loop.
- Array aliases share mutation. `a.slice(start, end)` creates a new array over a half-open range. Use `push`, `pop`, `insert`, `removeAt`, `contains`, `indexOf`, `reverse`, or `sort` when supported for the element type. A comparator has type `bool(T, T)` and returns whether the first argument belongs before the second. Sorting is stable. Compare array contents explicitly and format their elements for diagnostics.
- `Set<T> s = [];` uses the declaration to choose a set literal. `append` throws on duplicates and `contains` tests membership. Sets have reference semantics and no positional indexing. Use a typed sentinel strategy when separating absence from membership matters.
- `public struct Point { int x; int y; }` defines a value type. Use `Point{x: 3, y: 4}` and include every field once. Struct value copies retain any reference-valued fields. A struct method can read its receiver, and a constructor can initialize fields. A bound struct method captures the value at selection.
- `public class Counter { ... }` defines a reference type. Construct with `new`, access members through the receiver, and use `this` inside methods. A class can extend one base. Use explicit overrides and `super` as needed. A bound class method retains its receiver. Use `public int get value() { ... }` and `public void set value(int n) { ... }` for accessors, and `public static ...` for shared members.
- Interfaces have individually declared concrete variants, for example `public interface Drawable<int> { string draw(int value); }`. Implement with `implements Drawable<int>` and exact public method signatures. There are no user-defined generic classes or generic functions. `Array<T>`, `Set<T>`, and browser reactive types are built-in parameterized families.

## Errors and testing semantics

- Use `throw new ArgumentError("message");` for bad arguments. Catch the expected type first, then a broad `Error` if required. Use `finally` for ownership cleanup. Keep native restrictions on returning through `finally` in mind.
- Distinguish a compiler diagnostic from a runtime fault. For example, the checker rejects incompatible signedness, whereas overflow, division by zero, invalid indexing, and null use can raise catchable runtime errors. Test rejection separately from runtime behavior.
- Exercise concrete values and typed null separately. For numbers test range endpoints and one value beyond. For collections test an empty value and an index at `length`. For object changes test aliasing or copying behavior through a call.

For exact forms, inspect guides [structure](../../../docs/guide/02-program-structure.md), [functions](../../../docs/guide/06-functions.md), [modules](../../../docs/guide/12-packages-and-files.md), [conversions](../../../docs/guide/13-floats-and-conversions.md), [errors](../../../docs/guide/14-errors.md), [arrays](../../../docs/guide/16-text-and-arrays.md), [numbers](../../../docs/guide/18-numbers.md), [structs](../../../docs/guide/19-structs.md), [classes](../../../docs/guide/24-classes.md), and [sets](../../../docs/guide/sets.md).

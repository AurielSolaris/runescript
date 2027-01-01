// ---- RuneScript runtime ----------------------------------------------------
// Embedded in single-file builds or shared as a module by web builds. The generator
// replaces the /*@NAME@*/ placeholders with data computed from Go, so the
// JavaScript target and the interpreter share one definition of diagnostic
// codes and Unicode tables.
//
// Values: int and uint, and the explicit widths up to 32 bits, are
// JavaScript numbers that are always integers in their type's range;
// int64 and uint64 are BigInts in their range; float and float64 are finite JavaScript numbers;
// float32 values are numbers that are exact float32 values (or NaN or
// infinite); floats follow IEEE 754, as in ActionScript 3; bool is
// a boolean; string is a well-formed string; errors are RSError objects;
// function values are functions taking a trailing call-site argument.
//
// The runtime linker selects sections, declarations, and object members
// according to the generated program. Inside createRuntime use one binding
// per declaration and one member per line in std objects and the returned
// object. Keep observable setup in standalone statements.

class RuneScriptError extends Error {
  constructor(code, file, line, col, detail) {
    super(`${file}:${line}:${col}: error ${code}: ${detail}`);
    this.name = "RuneScriptError";
    this.code = code;
    this.file = file;
    this.line = line;
    this.col = col;
    this.detail = detail;
  }
}

function createRuntime() {
  "use strict";
  const CODES = /*@CODES@*/;
  const MAX_DEPTH = /*@MAX_DEPTH@*/;
  const INT_MIN = -2147483648;
  const INT_MAX = 2147483647;
  const UINT_MAX = 4294967295;

  const callState = { files: [], sites: [], depth: 0 };
  const host = {};
  // fatal is set once an error that cannot be caught (the call-depth
  // limit) is on its way out: catch clauses let it pass and finally blocks
  // are skipped, as in the interpreter.
  const faultState = { fatal: false };

  // RSError is a RuneScript error value. code is the diagnostic it is
  // reported with if nothing catches it; site is where it was raised (-1
  // until it is thrown). The module exports it, so JavaScript called
  // through extern functions can receive, create, return, and throw
  // RuneScript errors: new RSError("RangeError", "too big", 7).
  class RSError {
    constructor(name, message = "", errorID = 0, code = CODES.uncaught, site = -1) {
      this.name = name;
      this.message = message;
      this.errorID = errorID;
      this.code = code;
      this.site = site;
    }
    toString() { return this.message === "" ? this.name : this.name + ": " + this.message; }
  }
  const SUPER = { RangeError: "Error", TypeError: "Error", ArgumentError: "Error" };
  const isA = (e, type) => {
    for (let t = e.name; t !== undefined; t = SUPER[t]) if (t === type) return true;
    return false;
  };
  const errorID = (code) => Number(code.slice(code.lastIndexOf("-") + 1));
  const newError = (name, message, id) => new RSError(name, message, id, CODES.uncaught, -1);
  const thrown = (e, site) => {
    if (e.site < 0) e.site = site;
    return e;
  };
  // FAULTS are the error types of runtime errors that can be caught.
  const FAULTS = { [CODES.overflow]: "RangeError", [CODES.divideByZero]: "RangeError", [CODES.nativeFailed]: "Error", [CODES.externThrew]: "Error", [CODES.noMountTarget]: "Error", [CODES.setDuplicate]: "Error", [CODES.index]: "RangeError", [CODES.shift]: "RangeError", [CODES.domValue]: "TypeError", [CODES.nullValue]: "TypeError" };

  // at returns the file, line, and column of a call site.
  const at = (site) => {
    const [f, line, col] = callState.sites[site];
    return [callState.files[f], line, col];
  };

  function fail(code, site, detail, type = FAULTS[code]) {
    if (type === undefined) {
      faultState.fatal = true;
      throw new RuneScriptError(code, ...at(site), detail);
    }
    throw new RSError(type, detail, errorID(code), code, site);
  }

  // report turns an error that nothing caught into the RuneScriptError
  // that run throws.
  function report(e) {
    const detail = e.code === CODES.uncaught ? "uncaught " + e.toString() : e.message;
    return new RuneScriptError(e.code, ...at(e.site), detail);
  }

  // ---- checked integer arithmetic (OQ-NUM-01: trap, never wrap) ----
  //
  // Operands are integers in range, so + and - are exact in doubles. A
  // product may not be, but whether it is in range is still decided
  // correctly; the exact value for the message comes from BigInt. Results
  // are normalized with |0 or >>>0, which also turns -0 into 0.

  const exact = {
    "+": (a, b) => a + b, "-": (a, b) => a - b,
    "*": (a, b) => a * b, "/": (a, b) => a / b,
  };

  function overflow(x, op, y, type, site) {
    const r = exact[op](BigInt(x), BigInt(y));
    fail(CODES.overflow, site, `integer overflow: ${x} ${op} ${y} = ${r} does not fit in '${type}'`);
  }

  function divisor(y, site) {
    if (y === 0) fail(CODES.divideByZero, site, "integer division by zero");
  }

  const int = (r, x, op, y, site) =>
    r >= INT_MIN && r <= INT_MAX ? r | 0 : overflow(x, op, y, "int", site);
  const uint = (r, x, op, y, site) =>
    r >= 0 && r <= UINT_MAX ? r >>> 0 : overflow(x, op, y, "uint", site);

  const addI = (x, y, s) => int(x + y, x, "+", y, s);
  const subI = (x, y, s) => int(x - y, x, "-", y, s);
  const mulI = (x, y, s) => int(x * y, x, "*", y, s);
  const divI = (x, y, s) => (divisor(y, s), int(Math.trunc(x / y), x, "/", y, s));
  const modI = (x, y, s) => (divisor(y, s), (x % y) | 0);
  const addU = (x, y, s) => uint(x + y, x, "+", y, s);
  const subU = (x, y, s) => uint(x - y, x, "-", y, s);
  const mulU = (x, y, s) => uint(x * y, x, "*", y, s);
  const divU = (x, y, s) => (divisor(y, s), Math.trunc(x / y) >>> 0);
  const modU = (x, y, s) => (divisor(y, s), (x % y) >>> 0);

  // The explicit widths (OQ-NUM-07). NARROW types are numbers; WIDE ones
  // (64-bit) are BigInts, whose arithmetic is exact. Both trap instead of
  // wrapping, with the interpreter's messages.
  const NARROW = {
    i8: [-128, 127, "int8"], i16: [-32768, 32767, "int16"], i32: [INT_MIN, INT_MAX, "int32"],
    u8: [0, 255, "uint8"], u16: [0, 65535, "uint16"], u32: [0, UINT_MAX, "uint32"],
  };
  const WIDE = {
    i64: [-9223372036854775808n, 9223372036854775807n, "int64"],
    u64: [0n, 18446744073709551615n, "uint64"],
  };
  function arN(op, x, y, k, site) {
    const [lo, hi, name] = NARROW[k];
    let r;
    switch (op) {
      case "+": r = x + y; break;
      case "-": r = x - y; break;
      case "*": r = x * y; break;
      case "/": divisor(y, site); r = Math.trunc(x / y); break;
      default: divisor(y, site); r = x % y;
    }
    return r >= lo && r <= hi ? r + 0 : overflow(x, op, y, name, site); // + 0 turns -0 into 0
  }
  // The width and range of each integer kind, for shifts.
  const INTS = {
    i: [32, INT_MIN, INT_MAX, "int"], u: [32, 0, UINT_MAX, "uint"],
    i8: [8, -128, 127, "int8"], i16: [16, -32768, 32767, "int16"], i32: [32, INT_MIN, INT_MAX, "int32"],
    u8: [8, 0, 255, "uint8"], u16: [16, 0, 65535, "uint16"], u32: [32, 0, UINT_MAX, "uint32"],
    i64: [64, -9223372036854775808n, 9223372036854775807n, "int64"],
    u64: [64, 0n, 18446744073709551615n, "uint64"],
  };
  // shift is x << n or x >> n (OQ-OP-02): the count must be from 0 to the
  // width minus 1, and << traps when it would lose bits. It is computed
  // with BigInt, so it is exact for every width.
  function shift(op, x, n, k, site) {
    const [bits, lo, hi, name] = INTS[k];
    if (n < 0 || n >= bits) fail(CODES.shift, site, `shift count ${n} is out of range for '${name}' (0 to ${bits - 1})`);
    const r = op === "<<" ? BigInt(x) << BigInt(n) : BigInt(x) >> BigInt(n); // >> on a BigInt is arithmetic
    if (r < lo || r > hi) fail(CODES.overflow, site, `integer overflow: ${x} << ${n} = ${r} does not fit in '${name}'`);
    return bits === 64 ? r : Number(r);
  }
  function arW(op, x, y, k, site) {
    const [lo, hi, name] = WIDE[k];
    let r;
    switch (op) {
      case "+": r = x + y; break;
      case "-": r = x - y; break;
      case "*": r = x * y; break;
      default:
        if (y === 0n) fail(CODES.divideByZero, site, "integer division by zero");
        r = op === "/" ? x / y : x % y; // BigInt division truncates toward zero
    }
    if (r < lo || r > hi) fail(CODES.overflow, site, `integer overflow: ${x} ${op} ${y} = ${r} does not fit in '${name}'`);
    return r;
  }

  // ga is generic int or uint arithmetic whose operands or result are
  // wide intermediates (OQ-NUM-01, option A; ir.Arith.Wide). Operands are
  // integers within int64, held as numbers when they are safe integers and
  // as BigInts otherwise, so === still compares them correctly. k is "w"
  // for a wide result, which must fit int64, or "i"/"u" for the outermost
  // operation, whose result must fit int or uint.
  const I64_MIN = -9223372036854775808n;
  const I64_MAX = 9223372036854775807n;
  function ga(op, x, y, k, site) {
    let r = null;
    if (typeof x === "number" && typeof y === "number" && op !== "/" && op !== "%") {
      r = op === "+" ? x + y : op === "-" ? x - y : x * y;
      if (!Number.isSafeInteger(r)) r = null; // inexact: redo it exactly
    }
    if (r === null) {
      const a = BigInt(x), b = BigInt(y);
      switch (op) {
        case "+": r = a + b; break;
        case "-": r = a - b; break;
        case "*": r = a * b; break;
        default:
          if (b === 0n) fail(CODES.divideByZero, site, "integer division by zero");
          r = op === "/" ? a / b : a % b; // BigInt division truncates toward zero
      }
      if (k === "w" && (r < I64_MIN || r > I64_MAX)) {
        fail(CODES.overflow, site, `integer overflow: ${x} ${op} ${y} = ${r} is beyond the int64 range of intermediate results`);
      }
      if (r >= -9007199254740991n && r <= 9007199254740991n) r = Number(r);
    }
    if (k === "i" ? !(r >= INT_MIN && r <= INT_MAX) : k === "u" && !(r >= 0 && r <= UINT_MAX)) {
      fail(CODES.overflow, site, `integer overflow: ${x} ${op} ${y} = ${r} does not fit in '${k === "i" ? "int" : "uint"}'`);
    }
    return typeof r === "number" ? r + 0 : r; // + 0 turns -0 into 0
  }

  // ---- floats ----
  //
  // Float arithmetic is JavaScript's own (IEEE 754, as in ActionScript 3),
  // emitted inline; float32 results are rounded with Math.fround.

  /*@F32STR@*/

  // ---- conversions ----
  //
  // cast(v, from, to, name, site) is the checked conversion (name) v, where
  // from and to are i(nt), u(int), f(loat/float64), f32, s(tring), b(ool).
  // The rules follow internal/conv and the interpreter exactly.
  const INT_RE = /^[+-]?[0-9]+$/;
  const FLOAT_RE = /^([+-]?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?|NaN|[+-]?Infinity)$/;
  const show = (v, from) =>
    from === "s" ? `"${v}"` : from === "f32" ? f32str(v) : from === "c" ? String.fromCodePoint(v) : String(v);
  function cast(v, from, to, name, site) {
    const outOfRange = () => fail(CODES.conversion, site, `cannot convert ${show(v, from)} to '${name}': out of range`, "RangeError");
    const notValid = (what) => fail(CODES.conversion, site, `cannot convert ${show(v, from)} to '${name}': not ${what}`, "TypeError");
    switch (to) {
      case "s":
        return show(v, from === "s" ? "" : from);
      case "c": {
        // chars are code points (OQ-CHAR-01)
        if (from === "c") return v;
        if (from === "s") {
          const cs = Array.from(v);
          if (cs.length !== 1) notValid("a single character");
          return cs[0].codePointAt(0);
        }
        if (!(v >= 0 && v <= 0x10FFFF && (v < 0xD800 || v > 0xDFFF))) {
          fail(CODES.conversion, site, `cannot convert ${show(v, from)} to 'char': not a Unicode scalar value`, "RangeError");
        }
        return Number(v);
      }
      case "b":
        if (from === "b") return v;
        if (v === "true" || v === "false") return v === "true";
        return notValid("'true' or 'false'");
      case "i64":
      case "u64": {
        // To a BigInt, from the exact value of v.
        let n;
        if (from === "s") {
          if (!INT_RE.test(v)) notValid("an integer");
          n = BigInt(v.replace("+", ""));
        } else if (typeof v === "bigint") {
          n = v;
        } else {
          const t = Math.trunc(v);
          if (!Number.isFinite(t)) outOfRange();
          n = BigInt(t);
        }
        const [lo, hi] = WIDE[to];
        if (n < lo || n > hi) outOfRange();
        return n;
      }
      case "i":
      case "u":
      case "i8": case "i16": case "i32":
      case "u8": case "u16": case "u32": {
        const [lo, hi] = to === "i" ? [INT_MIN, INT_MAX] : to === "u" ? [0, UINT_MAX] : NARROW[to];
        if (typeof v === "bigint") {
          if (v < lo || v > hi) outOfRange();
          return Number(v);
        }
        let n;
        if (from === "s") {
          if (!INT_RE.test(v)) notValid("an integer");
          n = Number(v); // exact while it can be in range
        } else {
          n = Math.trunc(v);
        }
        if (!(n >= lo && n <= hi)) outOfRange();
        return n === 0 ? 0 : n;
      }
      default: {
        let f = v;
        if (from === "s") {
          if (!FLOAT_RE.test(v)) notValid("a number");
          f = Number(v);
        } else if (typeof v === "bigint") {
          f = Number(v); // the nearest float64, as in the interpreter
        }
        return to === "f32" ? Math.fround(f) : f;
      }
    }
  }

  // ---- arrays (OQ-TYPE-02a) ----
  //
  // Arrays are JavaScript arrays, held by reference as in RuneScript.
  // Every access is bounds-checked, in the interpreter's order.

  function setAppend(set, value, site) {
    if (set.has(value)) fail(CODES.setDuplicate, site, "duplicate value in set");
    set.add(value);
  }
  function setNew(values, site) {
    const set = new Set();
    for (const value of values) setAppend(set, value, site);
    return set;
  }

  function checkIndex(a, i, site) {
    if (!(i >= 0 && i < a.length)) fail(CODES.index, site, `index ${i} is out of range for an array of length ${a.length}`);
    return Number(i); // a 64-bit index is a BigInt
  }
  const aget = (a, i, site) => a[checkIndex(a, i, site)];
  function aset(a, i, v, site) {
    a[checkIndex(a, i, site)] = v;
  }
  // aupd is a[i] op= v: f computes the new element from the old one.
  function aupd(a, i, f, site) {
    const v = f(a[checkIndex(a, i, site)]);
    a[checkIndex(a, i, site)] = v;
  }
  function apop(a, site) {
    if (a.length === 0) fail(CODES.index, site, "pop from an empty array");
    return a.pop();
  }
  function ainsert(a, i, v, site) {
    if (!(i >= 0 && i <= a.length)) fail(CODES.index, site, `index ${i} is out of range for inserting into an array of length ${a.length}`);
    a.splice(Number(i), 0, v);
  }
  function aremove(a, i, site) {
    return a.splice(checkIndex(a, i, site), 1)[0];
  }
  function aslice(a, lo, hi, site) {
    if (!(lo >= 0 && lo <= hi && hi <= a.length)) fail(CODES.index, site, `slice [${lo}, ${hi}) is out of range for an array of length ${a.length}`);
    return a.slice(Number(lo), Number(hi));
  }
  // aindex is indexOf (and contains): eq compares structs, null means ===.
  function aindex(a, v, eq, site) {
    for (let i = 0; i < a.length; i++) {
      if (eq === null ? a[i] === v : eq(a[i], v)) return i;
    }
    return -1;
  }
  function areverse(a, site) {
    a.reverse();
  }
  // strLess orders strings by UTF-8 bytes, as std:string's compare does.
  function strLess(x, y) {
    const n = Math.min(x.length, y.length);
    for (let i = 0; i < n; i++) {
      const c = x.charCodeAt(i), d = y.charCodeAt(i);
      if (c !== d) return (c >= 0xD800 ? (c >= 0xE000 ? c - 0x800 : c + 0x2000) : c) < (d >= 0xD800 ? (d >= 0xE000 ? d - 0x800 : d + 0x2000) : d);
    }
    return x.length < y.length;
  }
  // asort sorts a in place with less: a RuneScript bool(T, T) function,
  // a two-argument helper (strLess), or null for <. It sorts a copy with
  // msort, the same top-down merge sort as the interpreter's mergeSort,
  // so less is called in the same order on both targets; the copy
  // replaces a's contents only when sorting finishes.
  function asort(a, less, site) {
    const cmp = less === null || less === strLess
      ? (x, y) => {
          requireValue(x, site);
          requireValue(y, site);
          return less === null ? x < y : strLess(x, y);
        }
      : (x, y) => requireValue(less(x, y, site), site);
    const work = a.slice();
    msort(work, new Array(work.length), 0, work.length, cmp);
    a.length = 0;
    for (const v of work) a.push(v);
  }
  function msort(a, tmp, lo, hi, less) {
    if (hi - lo < 2) return;
    const mid = lo + ((hi - lo) >> 1);
    msort(a, tmp, lo, mid, less);
    msort(a, tmp, mid, hi, less);
    let i = lo, j = mid, k = lo;
    while (i < mid && j < hi) tmp[k++] = less(a[j], a[i]) ? a[j++] : a[i++];
    while (i < mid) tmp[k++] = a[i++];
    while (j < hi) tmp[k++] = a[j++];
    for (k = lo; k < hi; k++) a[k] = tmp[k];
  }

  // ---- structs (OQ-STRUCT-01) ----
  //
  // A struct is a plain object that is never changed once built: a field
  // assignment builds a changed copy (withField), so objects can be shared
  // freely while behaving as values, exactly as in the interpreter.

  function withField(o, k, v) {
    const r = Object.assign({}, o);
    r[k] = v;
    return r;
  }
  // structEq is == on two structs of the same type, whose fields are all
  // comparable: numbers (NaN equals nothing), strings, bools, chars,
  // structs, and objects (by identity).
  function structEq(a, b) {
    if (a === null || b === null) return a === b;
    for (const k in a) {
      const x = a[k], y = b[k];
      if (x !== null && typeof x === "object" && !(x instanceof Obj) ? !structEq(x, y) : x !== y) return false;
    }
    return true;
  }

  // ---- classes (OQ-CLASS-01) ----
  //
  // An object is an instance of a JavaScript class the program defines
  // for its RuneScript class, extending Obj, with one property per field.
  // Objects are references, compared with ===. fupd is a compound field
  // assignment (o.x += v): f computes the new value from the old one.

  const staticFields = new Map();
  function staticGet(init, site) {
    const entry = staticFields.get(init);
    if (entry) {
      if (entry.initializing) fail(CODES.nativeFailed, site, "cyclic static field initialization");
      return entry.value;
    }
    staticFields.set(init, { initializing: true });
    try {
      const value = init(site);
      staticFields.set(init, { value });
      return value;
    } catch (error) {
      staticFields.delete(init);
      throw error;
    }
  }
  function staticSet(init, site, value) {
    staticGet(init, site);
    staticFields.set(init, { value: value() });
  }

  class Obj {}
  function fupd(o, k, f) {
    o[k] = f(o[k]);
  }

  // ---- calls ----

  // enter runs at the start of every function body; site is where it was
  // called from. leave runs when the body finishes, however it finishes.
  function enter(site) {
    if (callState.depth >= MAX_DEPTH) fail(CODES.callDepth, site, `maximum call depth (${MAX_DEPTH}) exceeded`);
    callState.depth++;
  }
  function leave() { callState.depth--; }

  // unwind converts the host's own stack overflow, which can come before
  // MAX_DEPTH, into the same runtime error, reported at the innermost call
  // site that has enough stack left to build the error.
  function unwind(e, site) {
    if (e instanceof RuneScriptError || e instanceof RSError) return e;
    if (e instanceof RangeError || (e && e.name === "InternalError")) {
      faultState.fatal = true;
      return new RuneScriptError(CODES.callDepth, ...at(site),
        `maximum call depth exceeded: the JavaScript host ran out of stack at depth ${callState.depth} (limit ${MAX_DEPTH})`);
    }
    return e;
  }

  // caught is what a catch clause sees: a RuneScript error. Anything else
  // (an error that cannot be caught) is thrown on.
  function caught(e, site) {
    if (e instanceof RSError && !faultState.fatal) return e;
    throw unwind(e, site);
  }

  function requireValue(value, site) {
    if (value === null) fail(CODES.nullValue, site, "operation requires a non-null value");
    return value;
  }

  const showNullable = (value, format) => value === null ? "null" : format(value);

  function trace(...args) {
    host.stdout(args.map(String).join(" ") + "\n");
  }

  // Fault is a deliberate failure of a standard library function: it
  // becomes a RuneScript error of the given type (stdlib.Fault in Go).
  class Fault {
    constructor(type, message) { this.type = type; this.message = message; }
  }

  // std holds the standard library packages a program uses; each one's
  // section adds itself.
  const std = {};

  // native calls a standard library function. Its failures become runtime
  // errors, and integer results are range-checked like the interpreter's.
  const nativeCallback = (fn, site) => (value) => requireValue(fn(value, site), site);

  function checkNativeArg(value, site) {
    requireValue(value, site);
    if (Array.isArray(value)) {
      for (const item of value) checkNativeArg(item, site);
    }
  }

  function native(site, name, result, impl, ...args) {
    for (const arg of args) checkNativeArg(arg, site);
    let r;
    try {
      r = impl(...args);
    } catch (e) {
      if (e instanceof RuneScriptError || e instanceof RSError) throw e;
      if (e instanceof Fault) fail(CODES.nativeFailed, site, `${name}: ${e.message}`, e.type);
      fail(CODES.nativeFailed, site, `${name} failed: ${e.message}`);
    }
    if ((result === "int" && !(r >= INT_MIN && r <= INT_MAX)) ||
        (result === "uint" && !(r >= 0 && r <= UINT_MAX))) {
      fail(CODES.overflow, site, `${name} returned ${r}, which does not fit in '${result}'`);
    }
    return r;
  }

  //@section extern
  // ---- extern (JavaScript) functions (OQ-JS-02) ----
  //
  // Arguments need no checks: RuneScript values are already valid
  // JavaScript values, and errors are RSError objects. Everything coming
  // back is checked against its declared type, because JavaScript code is
  // not type-checked: a wrong value throws a RuneScript TypeError
  // (externResult), and a JavaScript exception becomes a RuneScript Error
  // (externThrew). An RSError thrown or returned by JavaScript crosses as
  // it is, once checked.

  const ERROR_TYPES = { Error: true, RangeError: true, TypeError: true, ArgumentError: true };

  // wellFormed reports whether s has no lone surrogates, so that it is a
  // valid RuneScript (UTF-8) string; toWellFormed replaces them by U+FFFD.
  function wellFormed(s) {
    for (let i = 0; i < s.length; i++) {
      const c = s.charCodeAt(i);
      if (c >= 0xD800 && c <= 0xDBFF) {
        const d = s.charCodeAt(i + 1);
        if (!(d >= 0xDC00 && d <= 0xDFFF)) return false;
        i++;
      } else if (c >= 0xDC00 && c <= 0xDFFF) {
        return false;
      }
    }
    return true;
  }
  const toWellFormed = (s) =>
    wellFormed(s) ? s : Array.from(s, (c) => (c.length === 1 && c >= "\uD800" && c <= "\uDFFF" ? "�" : c)).join("");

  // describe names a JavaScript value in an error message.
  function describe(v) {
    if (typeof v === "string") return toWellFormed(JSON.stringify(v));
    if (typeof v === "bigint") return v + "n";
    if (typeof v === "function") return "a function";
    if (v instanceof RSError) return "an error value (" + toWellFormed(String(v.name)) + ")";
    if (v instanceof Error) return "a JavaScript " + toWellFormed(String(v.name));
    if (v !== null && typeof v === "object") return "an object";
    return String(v);
  }

  const validError = (e) =>
    e instanceof RSError && ERROR_TYPES[e.name] === true && typeof e.message === "string" && wellFormed(e.message) &&
    Number.isInteger(e.errorID) && e.errorID >= INT_MIN && e.errorID <= INT_MAX;

  // fromJS converts a JavaScript Error into a RuneScript error value.
  const fromJS = (e) =>
    newError(e.name === "RangeError" || e.name === "TypeError" ? e.name : "Error", toWellFormed(String(e.message)), 0);

  // Class objects cross extern calls as immutable views of their public
  // fields. Only views issued by this runtime can cross back as objects.
  const externObjects = new WeakMap();
  const externViews = new WeakMap();
  function registerExternObject(object, types, fields) {
    externObjects.set(object, { object, types, fields, view: null });
  }
  function externObjectArgument(object) {
    if (object === null) return null;
    const meta = externObjects.get(object);
    if (meta.view) return meta.view;
    const view = Object.create(null);
    for (const [name, slot, nested] of meta.fields) {
      Object.defineProperty(view, name, { enumerable: true,
        get: () => nested ? externObjectArgument(object[slot]) : object[slot] });
    }
    meta.view = Object.freeze(view);
    externViews.set(meta.view, meta);
    return meta.view;
  }
  function externObjectResult(value, type, bad) {
    if (value === null) return null;
    const meta = externViews.get(value);
    return meta && meta.types.indexOf(type) >= 0 ? meta.object : bad();
  }

  // ext calls the extern function name of module. kind is the result's
  // conversion code (i, u, f, f32, b, s), "v" for void, or an error type's
  // name; type is the result type as written.
  function ext(site, name, module, kind, type, fn, ...args) {
    if (typeof fn !== "function") {
      fail(CODES.externThrew, site, `${module} has no function '${name}'`);
    }
    let r;
    try {
      r = fn(...args);
    } catch (e) {
      if (e instanceof RuneScriptError) throw e;
      if (validError(e)) throw thrown(e, site);
      if (e instanceof RSError) {
        fail(CODES.externResult, site, `${name} threw an invalid error value`, "TypeError");
      }
      const what = e instanceof Error ? toWellFormed(String(e.name)) + ": " + toWellFormed(String(e.message)) : describe(e);
      fail(CODES.externThrew, site, `${name} threw ${what}`);
    }
    const bad = () => fail(CODES.externResult, site, `${name} returned ${describe(r)}, but its result type is '${type}'`, "TypeError");
    if (typeof kind === "function") return kind(r, bad);
    switch (kind) {
      case "i":
        return typeof r === "number" && Number.isInteger(r) && r >= INT_MIN && r <= INT_MAX ? r + 0 : bad();
      case "u":
        return typeof r === "number" && Number.isInteger(r) && r >= 0 && r <= UINT_MAX ? r + 0 : bad();
      case "f":
        return typeof r === "number" ? r : bad();
      case "f32":
        return typeof r === "number" ? Math.fround(r) : bad(); // rounded (owner decision)
      case "b":
        return typeof r === "boolean" ? r : bad();
      case "s":
        return typeof r === "string" && wellFormed(r) ? r : bad();
      case "v":
        return r === undefined ? r : bad();
    }
    if (validError(r) && isA(r, kind)) return r;
    if (r instanceof Error && !(r instanceof RSError)) {
      const e = fromJS(r);
      if (isA(e, kind)) return e;
    }
    return bad();
  }

  //@end

  //@section dom
  // ---- runes and the DOM (rune:dom, OQ-DOM-01) ----
  //
  // A rune is a signal, as in SolidJS. A binding is a computation that
  // updates one part of the DOM: reading a rune while a binding runs
  // subscribes the binding to it, and setting the rune runs exactly the
  // bindings that read it. There is no virtual DOM and no re-rendering.
  //
  // Bindings form an ownership tree: a binding created while another runs
  // belongs to it, and is disposed when its owner runs again or is
  // disposed, so an $if branch that is removed takes its bindings along.

  // Shared and page-only helpers must see the same live scope and queue state.
  const rx = { owner: null, batching: 0, flushing: false, tracking: true };

  function scope(parent) {
    const s = { parent, deps: new Set(), kids: [], cleanup: [], dead: false };
    if (parent) parent.kids.push(s);
    return s;
  }
  function dispose(s) {
    for (const subs of s.deps) subs.delete(s);
    s.deps.clear();
    if (s.context) s.context.clear();
    // One failing disposer must not strand the other resources.
    const kids = s.kids;
    s.kids = [];
    for (const k of kids) k.dead = true;
    let failure;
    for (const k of kids) {
      try { dispose(k); } catch (error) { failure = failure || error; }
    }
    if (s.tasks) for (const cancel of s.tasks) cancel();
    for (const cleanup of s.cleanup.splice(0).reverse()) {
      try { within(null, cleanup); } catch (error) { failure = failure || error; }
    }
    if (failure) throw failure;
  }
  function within(s, fn) {
    const prev = rx.owner;
    rx.owner = s;
    try {
      return fn();
    } finally {
      rx.owner = prev;
    }
  }
  // Derived values settle before DOM bindings, then user effects. Sets
  // deduplicate work when several dependencies change in the same batch.
  const queues = [new Set(), new Set(), new Set()];
  function drain(derivedOnly) {
    let steps = 0;
    while (true) {
      const queue = queues[0].size || derivedOnly ? queues[0] : queues[1].size ? queues[1] : queues[2];
      if (!queue.size) return;
      const b = queue.values().next().value;
      queue.delete(b);
      if (++steps > 100000) throw new Error("Reactive update cycle");
      b.run();
    }
  }
  function flush() {
    if (rx.flushing || rx.batching) return;
    rx.flushing = true;
    try {
      drain(false);
    } finally {
      rx.flushing = false;
      for (const q of queues) q.clear();
    }
  }
  function bind(fn, priority = 1) {
    const b = scope(rx.owner);
    b.priority = priority;
    b.run = () => {
      if (b.dead) return;
      dispose(b);
      const prev = rx.tracking;
      rx.tracking = true;
      try {
        within(b, fn);
      } finally {
        rx.tracking = prev;
      }
      if (b.rendered) {
        for (let s = b.parent; s; s = s.parent) {
          if (s.updates) for (const notify of s.updates) notify();
        }
      }
      b.rendered = true;
    };
    b.run();
    return b;
  }

  /*@BROWSER@*/
  function signal(value) {
    const subs = new Set();
    return {
      get() {
        if (rx.tracking && rx.owner && rx.owner.run) {
          subs.add(rx.owner);
          rx.owner.deps.add(subs);
        }
        return value;
      },
      set(v) {
        if (Object.is(v, value)) return;
        value = v;
        for (const b of subs) queues[b.priority].add(b);
        flush();
      },
    };
  }
  function computed(fn, site) {
    if (!rx.owner) fail(CODES.domValue, site, "computed requires a component");
    const cell = signal(undefined);
    bind(() => cell.set(fn(site)), 0);
    return {
      get() {
        if (rx.batching && !rx.flushing) drain(true);
        return cell.get();
      },
    };
  }
  function domBatch(fn, site) {
    rx.batching++;
    try { fn(site); }
    finally {
      rx.batching--;
      flush();
    }
  }
  function domUntrack(fn, site) {
    const prev = rx.tracking;
    rx.tracking = false;
    try { return fn(site); }
    finally { rx.tracking = prev; }
  }
  function domEffect(fn, site) {
    if (!rx.owner) fail(CODES.domValue, site, "effect requires a component");
    bind(() => fn(site), 2);
  }
  function domCleanup(fn, site) {
    if (!rx.owner || rx.owner.priority !== 2) fail(CODES.domValue, site, "onCleanup requires an effect");
    rx.owner.cleanup.push(() => fn(site));
  }
  function domNextTick(fn, site) {
    if (rx.owner) domMount(fn, site);
    else queueMicrotask(() => fn(site));
  }
  function domUpdate(fn, site) {
    const s = rx.owner;
    if (!s) fail(CODES.domValue, site, "onUpdate requires a component");
    if (!s.updates) s.updates = new Set();
    let scheduled = false;
    const notify = () => {
      if (scheduled) return;
      scheduled = true;
      queueMicrotask(() => {
        scheduled = false;
        if (s.updates.has(notify)) fn(site);
      });
    };
    s.updates.add(notify);
    s.cleanup.push(() => s.updates.delete(notify));
  }

  const SVG_NS = "http://www.w3.org/2000/svg";
  const el = (svg, tag) => (svg ? document.createElementNS(SVG_NS, tag) : document.createElement(tag));
  const text = (parent, s) => parent.appendChild(document.createTextNode(s));

  // display turns a value from {{ }} into text, as trace does.
  const display = (v, kind) => (kind === "f32" ? f32str(v) : String(v));

  // bindText keeps a text node equal to {{ fn() }}.
  function bindText(parent, fn, kind) {
    const t = text(parent, "");
    bind(() => {
      t.data = display(fn(), kind);
    });
  }

  // bindNode keeps the element {{ fn() }} (a child component) in place.
  function bindNode(parent, fn) {
    const start = parent.appendChild(document.createComment(""));
    const anchor = parent.appendChild(document.createComment(""));
    bind(() => {
      const n = fn();
      for (let node = start.nextSibling; node !== anchor;) {
        const following = node.nextSibling;
        node.remove();
        node = following;
      }
      anchor.parentNode.insertBefore(n, anchor);
    });
    return parent;
  }

  function bindComponent(parent, props, render) {
    return bindNode(parent, () => {
      const args = props();
      return domUntrack(() => render(...args));
    });
  }

  // safeURL rejects URLs that would run script, so that a {{ }} value
  // can never inject code into a link, as text can never inject markup.
  function safeURL(v, site, name) {
    if (/^[\u0000- ]*(javascript|vbscript|data):/i.test(v.replace(/[\t\n\r]/g, ""))) {
      fail(CODES.domValue, site, `${name}: refusing the URL ${JSON.stringify(v)}, which would run script`, "TypeError");
    }
    return v;
  }

  // attr sets a static attribute; bool attributes are present or absent.
  const attr = (e, name, v) => (v === true ? e.setAttribute(name, "") : e.setAttribute(name, v));

  // bindAttr keeps the attribute name equal to {{ fn() }}. kind is "bool",
  // "url", "f32", or "" (any other value is shown as text); values, if
  // not null, are the keywords the attribute allows.
  function bindAttr(e, name, fn, kind, values, site) {
    bind(() => {
      const v = fn();
      if (kind === "bool") {
        if (v) e.setAttribute(name, "");
        else e.removeAttribute(name);
        return;
      }
      let s = display(v, kind);
      if (values !== null && values.indexOf(s) < 0) {
        fail(CODES.domValue, site, `${name}: ${JSON.stringify(s)} is not one of ${values.map((x) => JSON.stringify(x)).join(", ")}`, "TypeError");
      }
      if (kind === "url") s = safeURL(s, site, name);
      e.setAttribute(name, s);
    });
  }

  // on calls the RuneScript function handler for the event. An error that
  // nothing caught is reported like run's: as a RuneScriptError.
  function on(e, event, handler, site, typed, options) {
    const owner = rx.owner;
    const listener = (ev) => {
      try {
        within(owner, () => domUntrack(() => typed ? handler(ev, site) : handler(site), site));
      } catch (x) {
        throw x instanceof RSError ? report(x) : x;
      }
    };
    e.addEventListener(event, listener, options);
    if (rx.owner) rx.owner.cleanup.push(() => e.removeEventListener(event, listener, options));
  }

  // when is $if: test() returns the index of the branch to show (-1 for
  // none), and build(i) builds branch i's nodes. A branch is rebuilt only
  // when the index changes.
  function when(parent, test, build) {
    const anchor = parent.appendChild(document.createComment(""));
    const holder = scope(rx.owner);
    let shown = -2, nodes = [];
    bind(() => {
      const i = test();
      if (i === shown) return;
      shown = i;
      dispose(holder);
      for (const n of nodes) n.remove();
      const branch = scope(holder);
      const frag = document.createDocumentFragment();
      if (i >= 0) within(branch, () => build(i, frag));
      nodes = Array.from(frag.childNodes);
      anchor.parentNode.insertBefore(frag, anchor);
    });
  }

  // each is $foreach: items() returns the array, and build(x, frag) builds
  // the nodes for element x. The list is rebuilt when a rune that items()
  // read changes. As in for each, the length is read before every element.
  function each(parent, items, build) {
    const anchor = parent.appendChild(document.createComment(""));
    const holder = scope(rx.owner);
    let nodes = [];
    bind(() => {
      const a = items();
      dispose(holder);
      for (const n of nodes) n.remove();
      const list = scope(holder);
      const frag = document.createDocumentFragment();
      within(list, () => {
        for (let i = 0; i < a.length; i++) build(a[i], frag);
      });
      nodes = Array.from(frag.childNodes);
      anchor.parentNode.insertBefore(frag, anchor);
    });
  }

  // Each keyed row owns a DOM range, including any dynamic children added
  // after its first render. Reconciliation retains the range and scope
  // for matching items and moves them as a unit when the order changes.
  function keyedEach(parent, items, key, equal, site, build) {
    const anchor = parent.appendChild(document.createComment(""));
    const holder = scope(rx.owner);
    let rows = new Map();
    const release = row => {
      row.scope.dead = true;
      const i = holder.kids.indexOf(row.scope);
      if (i !== -1) holder.kids.splice(i, 1);
      try {
        dispose(row.scope);
      } finally {
        const stop = row.end.nextSibling;
        for (let node = row.start; node && node !== stop;) {
          const next = node.nextSibling;
          node.remove();
          node = next;
        }
      }
    };
    bind(() => {
      const incoming = new Map();
      const a = items();
      for (let i = 0; i < a.length; i++) {
        const item = a[i];
        const id = key(item);
        if (id === null || incoming.has(id)) {
          fail(CODES.domValue, site, id === null ? "$foreach key is null" : "duplicate $foreach key");
        }
        incoming.set(id, item);
      }
      const next = new Map(), created = [];
      try {
        for (const [id, item] of incoming) {
          const prior = rows.get(id);
          if (prior && equal(prior.item, item)) {
            next.set(id, prior);
            continue;
          }
          const fragment = document.createDocumentFragment();
          const start = fragment.appendChild(document.createComment(""));
          const end = document.createComment("");
          const owner = scope(holder);
          const row = { item, start, end, scope: owner };
          created.push(row);
          try { within(owner, () => build(item, fragment)); }
          finally { fragment.appendChild(end); }
          next.set(id, row);
        }
      } catch (error) {
        for (const row of created) {
          try { release(row); } catch (_) {}
        }
        throw error;
      }
      let failure;
      for (const [id, row] of rows) {
        if (next.get(id) !== row) {
          try { release(row); } catch (error) { failure = failure || error; }
        }
      }
      let before = anchor;
      for (const row of Array.from(next.values()).reverse()) {
        if (row.end.nextSibling !== before) {
          const stop = row.end.nextSibling;
          const fragment = document.createDocumentFragment();
          for (let node = row.start; node !== stop;) {
            const following = node.nextSibling;
            fragment.appendChild(node);
            node = following;
          }
          anchor.parentNode.insertBefore(fragment, before);
        }
        before = row.start;
      }
      rows = next;
      if (failure) throw failure;
    });
  }

  function domRef() {
    return {
      node: null,
      ready() { return !!(this.node && this.node.isConnected); },
      get(site) {
        if (!this.ready()) fail(CODES.domValue, site, "ElementRef has no mounted element");
        return this.node;
      },
    };
  }
  function attachRef(node, ref, site) {
    if (ref.node) fail(CODES.domValue, site, "ElementRef already has an element");
    ref.node = node;
    if (rx.owner) rx.owner.cleanup.push(() => { ref.node = null; });
  }

  function domDispatch(node, name, detail) {
    return node.dispatchEvent(new CustomEvent("rune:" + name, { detail, bubbles: true, cancelable: true }));
  }
  function eventDetail(event, field) {
    if (field === "detail") return typeof event.detail === "string" ? event.detail : "";
    if (field === "touchCount") return event.touches.length;
    if (field === "changedTouchCount") return event.changedTouches.length;
    if (field === "text") return event.clipboardData ? event.clipboardData.getData("text/plain") : "";
    return event[field] || "";
  }
  function scopedCSS(root, css) {
    const sheet = document.createElement("style");
    sheet.textContent = "@scope { " + css + " }";
    root.appendChild(sheet);
  }
  function bindClass(node, key, fn) {
    bind(() => node.classList.toggle(key, fn()));
  }
  function bindStyle(node, key, fn) {
    bind(() => node.style.setProperty(key, fn()));
  }
  function inputField(event, name, fallback) {
    const value = event.target && event.target[name];
    return value == null ? fallback : value;
  }
  function bindInput(node, name, cell, site) {
    bind(() => {
      const value = cell.get();
      if (node[name] !== value) node[name] = value;
    });
    on(node, "input", () => cell.set(node[name]), site, false);
  }

  // Only linked for the development server. No state is serialized or
  // sent over the network. Ambiguous repeated instances start fresh.
  function devSession() {
    const cells = new Set();
    const roots = new Set();
    const components = new Set();
    const listeners = new Set();
    const effects = new Set();
    let saved = new Map();
    function track(set, item) {
      set.add(item);
      if (rx.owner) rx.owner.cleanup.push(() => set.delete(item));
      return item;
    }
    return {
      component(name) { track(components, { name }); },
      cell(name, type, value) {
        const key = name + ":" + type;
        if (saved.has(key) && value.set) {
          value.set(saved.get(key));
          saved.delete(key);
        }
        track(cells, { key, name, type, value });
        return value;
      },
      renderApp(component, selector, site) {
        roots.add(selector);
        renderApp(component, selector, site);
      },
      on(node, event, fn, site, typed, options) {
        const item = track(listeners, { event, tag: node.tagName });
        on(node, event, (...args) => {
          if (options && options.once) listeners.delete(item);
          return fn(...args);
        }, site, typed, options);
      },
      domEffect(fn, site) {
        const item = track(effects, { runs: 0 });
        domEffect((pos) => { item.runs++; fn(pos); }, site);
      },
      snapshot() {
        const state = new Map();
        const seen = new Set();
        for (const item of cells) {
          if (!item.value.set) continue;
          if (seen.has(item.key)) state.delete(item.key);
          else state.set(item.key, item.value.get());
          seen.add(item.key);
        }
        return state;
      },
      restore(state) { saved = state; },
      finish() { saved.clear(); },
      inspect() {
        return {
          components: Array.from(components, item => item.name),
          signals: Array.from(cells, item => ({ name: item.name, type: item.type, value: item.value.get() })),
          listeners: Array.from(listeners, item => item.tag + " · " + item.event),
          effects: Array.from(effects, item => item.runs),
          route: routes.selector ? routes.path : "",
        };
      },
      dispose() {
        routerStop();
        for (const selector of roots) domUnmount(selector);
        roots.clear();
        cells.clear();
        effects.clear();
        listeners.clear();
        components.clear();
      },
    };
  }

  const mountedRoots = new WeakMap();
  function domUnmount(selector) {
    const target = document.querySelector(selector);
    if (!target || !mountedRoots.has(target)) return false;
    const root = mountedRoots.get(target);
    mountedRoots.delete(target);
    root.dead = true;
    try { dispose(root); }
    finally { while (target.firstChild) target.removeChild(target.firstChild); }
    return true;
  }
  function domFocus(selector) {
    const node = document.querySelector(selector);
    if (!node || !node.focus) return false;
    node.focus();
    return document.activeElement === node;
  }
  function domScroll(selector) {
    const node = document.querySelector(selector);
    if (!node || !node.scrollIntoView) return false;
    node.scrollIntoView();
    return true;
  }
  function domMount(callback, site) {
    if (!rx.owner) fail(CODES.domValue, site, "onMount requires a component");
    const s = rx.owner;
    let active = true;
    s.cleanup.push(() => { active = false; });
    queueMicrotask(() => {
      if (active) within(s, () => domUntrack(callback, site));
    });
  }
  // Tasks belong to the creating scope. One-shot tasks remove their
  // cancellation handle when they fire, even inside an animation loop.
  function ownTask(schedule, clear, repeat, callback, site) {
    const s = rx.owner;
    if (!s || s.dead) fail(CODES.domValue, site, "scheduler requires a live component or effect");
    if (!s.tasks) s.tasks = new Set();
    const cancel = () => {
      if (s.tasks.delete(cancel)) clear(id);
    };
    const id = schedule((...args) => {
      if (!s.tasks.has(cancel)) return;
      if (!repeat) s.tasks.delete(cancel);
      within(s, () => domUntrack(() => callback(...args, site), site));
    });
    s.tasks.add(cancel);
    return cancel;
  }
  function domTimeout(ms, callback, site) {
    return ownTask(fn => setTimeout(fn, ms), clearTimeout, false, callback, site);
  }
  function domInterval(ms, callback, site) {
    return ownTask(fn => setInterval(fn, ms), clearInterval, true, callback, site);
  }
  function domFrame(callback, site) {
    return ownTask(requestAnimationFrame, cancelAnimationFrame, false, callback, site);
  }
  function domDestroy(callback, site) {
    if (!rx.owner) fail(CODES.domValue, site, "onDestroy requires a component");
    rx.owner.cleanup.push(() => callback(site));
  }

  // One route table per runtime instance. No browser access until mount.
  const routes = { entries: [], params: new Map(), query: new URLSearchParams(), path: "/" };
  function routerRoute(pattern, component, site) {
    if (!pattern.startsWith("/") || /[?#]/.test(pattern)) fail(CODES.domValue, site, "expected a route beginning with /");
    routes.entries.push([pattern.split("/"), component]);
  }
  function routerFallback(component) {
    routes.fallback = component;
  }
  function routerParam(name) {
    return routes.params.get(name) || "";
  }
  function routerQuery(name) {
    return routes.query.get(name) || "";
  }
  function routerPath() {
    return routes.path;
  }
  function routeRender() {
    const raw = routes.mode === "hash" ? location.hash.slice(1) || "/" : location.pathname + location.search;
    const split = raw.indexOf("?");
    routes.path = split < 0 ? raw : raw.slice(0, split);
    routes.query = new URLSearchParams(split < 0 ? "" : raw.slice(split + 1));
    routes.params.clear();
    const parts = routes.path.split("/");
    let selected = routes.fallback;
    for (const [pattern, component] of routes.entries) {
      if (parts.length !== pattern.length) continue;
      const params = new Map();
      const matches = pattern.every((key, i) => {
        if (!key.startsWith(":")) return key === parts[i];
        if (!parts[i]) return false;
        try { params.set(key.slice(1), decodeURIComponent(parts[i])); }
        catch (error) { return false; }
        return true;
      });
      if (matches) {
        routes.params = params;
        selected = component;
        break;
      }
    }
    const token = {};
    routes.pending = token;
    if (selected && selected.load) {
      domUnmount(routes.selector);
      selected.load().then(component => {
        if (routes.pending === token) renderApp(component, routes.selector, routes.site);
      }, error => {
        if (routes.pending !== token) return;
        if (routes.fallback) renderApp(routes.fallback, routes.selector, routes.site);
        else throw error;
      });
    } else if (selected) renderApp(selected, routes.selector, routes.site);
    else domUnmount(routes.selector);
  }
  function routerStop() {
    if (!routes.selector) return;
    window.removeEventListener(routes.event, routeRender);
    domUnmount(routes.selector);
    routes.pending = null;
    routes.selector = null;
  }
  function routerMount(selector, mode, site) {
    if (!["hash", "history", "page"].includes(mode)) fail(CODES.domValue, site, "expected hash, history or page");
    if (!document.querySelector(selector)) fail(CODES.noMountTarget, site, "router mount target missing");
    routerStop();
    Object.assign(routes, {selector, mode, site, event: mode === "hash" ? "hashchange" : "popstate"});
    routeRender();
    window.addEventListener(routes.event, routeRender);
  }
  function routeGo(path, replace, site) {
    if (!routes.selector || !path.startsWith("/") || path.startsWith("//") || /[\\#\u0000-\u001f]/.test(path)) {
      fail(CODES.domValue, site, "navigation needs a mounted router and a local absolute path");
    }
    if (routes.mode === "page") {
      if (replace) location.replace(path);
      else location.assign(path);
      return;
    }
    const href = routes.mode === "hash" ? "#" + path : path;
    if (replace) history.replaceState(null, "", href);
    else history.pushState(null, "", href);
    routeRender();
  }
  function routerNavigate(path, site) {
    routeGo(path, false, site);
  }
  function routerReplace(path, site) {
    routeGo(path, true, site);
  }

  // renderApp calls the component and puts its element into the first
  // element selector matches, replacing what was there.
  function renderApp(component, selector, site) {
    const target = typeof document === "undefined" ? null : document.querySelector(selector);
    if (target === null) {
      fail(CODES.noMountTarget, site, `renderApp: no element matches ${JSON.stringify(selector)}`);
    }
    domUnmount(selector);
    const root = scope(null);
    let node;
    try {
      node = within(root, () => component(site));
    } catch (error) {
      dispose(root);
      throw error;
    }
    if (node.parentNode !== target) {
      while (target.firstChild) target.removeChild(target.firstChild);
      target.appendChild(node);
    }
    mountedRoots.set(target, root);
  }

  //@end

  //@section string
  // ---- std:string ----
  //
  // Positions and lengths are UTF-8 byte offsets, as in Go (owner decision,
  // v0.2). RuneScript strings are always valid UTF-8, so they map one to
  // one onto well-formed JavaScript strings; offsets are converted at the
  // boundary. Case mapping, case folding, and white space use tables taken
  // from Go's unicode package by the generator, so results match the
  // interpreter exactly.

  // utf8Len is the UTF-8 length of s[from:to] (UTF-16 indexes).
  function utf8Len(s, from = 0, to = s.length) {
    let n = 0;
    for (let i = from; i < to; i++) {
      const c = s.charCodeAt(i);
      if (c < 0x80) n += 1;
      else if (c < 0x800) n += 2;
      else if (c >= 0xD800 && c <= 0xDBFF) { n += 4; i++; }
      else n += 3;
    }
    return n;
  }
  const byteIndex = (s, i) => (i < 0 ? -1 : utf8Len(s, 0, i));
  const codePoints = (s) => Array.from(s, (c) => c.codePointAt(0));
  const width = (cp) => (cp > 0xFFFF ? 2 : 1);

  // Tables are flat runs [start, count, step, delta, ...]: for k < count,
  // code point start+k*step maps to itself plus delta.
  function table(runs) {
    const m = new Map();
    for (let i = 0; i < runs.length; i += 4) {
      const [start, count, step, delta] = runs.slice(i, i + 4);
      for (let k = 0; k < count; k++) m.set(start + k * step, start + k * step + delta);
    }
    return m;
  }
  const lazy = (runs) => { let m = null; return () => m ?? (m = table(runs)); };
  const upper = lazy(/*@UPPER@*/);
  const lower = lazy(/*@LOWER@*/);
  const title = lazy(/*@TITLE@*/);
  const fold = lazy(/*@FOLD@*/);
  const SPACE = new Set(/*@SPACE@*/);

  const mapCase = (s, tab) => {
    const m = tab();
    let out = "";
    for (const c of s) {
      const cp = c.codePointAt(0);
      out += m.has(cp) ? String.fromCodePoint(m.get(cp)) : c;
    }
    return out;
  };

  function indexAny(s, chars, last) {
    if (chars === "") return -1;
    const set = new Set(codePoints(chars));
    let found = -1;
    for (let i = 0; i < s.length;) {
      const cp = s.codePointAt(i);
      if (set.has(cp)) {
        found = i;
        if (!last) break;
      }
      i += width(cp);
    }
    return byteIndex(s, found);
  }

  // The trim helpers take a predicate on code points: a set's has, or a
  // RuneScript callback. They call it in the same order as Go does.
  function trimLeft(s, has) {
    let i = 0;
    while (i < s.length && has(s.codePointAt(i))) i += width(s.codePointAt(i));
    return s.slice(i);
  }
  // before is the code point ending at UTF-16 index j.
  const before = (s, j) => s.codePointAt(j >= 2 && s.charCodeAt(j - 1) >= 0xDC00 && s.charCodeAt(j - 1) <= 0xDFFF ? j - 2 : j - 1);
  function trimRight(s, has) {
    let j = s.length;
    while (j > 0) {
      const cp = before(s, j);
      if (!has(cp)) break;
      j -= width(cp);
    }
    return s.slice(0, j);
  }
  const cutset = (chars) => { const set = new Set(codePoints(chars)); return (cp) => set.has(cp); };
  const spaces = (cp) => SPACE.has(cp);

  // indexFunc is the byte offset of the first (or, if last, the last)
  // character f accepts, or -1.
  function indexFunc(s, f, last) {
    if (last) {
      for (let j = s.length; j > 0;) {
        const cp = before(s, j);
        j -= width(cp);
        if (f(cp)) return byteIndex(s, j);
      }
      return -1;
    }
    for (let i = 0; i < s.length;) {
      const cp = s.codePointAt(i);
      if (f(cp)) return byteIndex(s, i);
      i += width(cp);
    }
    return -1;
  }

  // compareUnits orders UTF-16 code units by code point, which is UTF-8
  // byte order: surrogates (D800-DFFF) sort after E000-FFFF.
  const fixup = (c) => (c >= 0xD800 ? (c >= 0xE000 ? c - 0x800 : c + 0x2000) : c);

  function count(s, sub) {
    if (sub === "") return codePoints(s).length + 1;
    return s.split(sub).length - 1;
  }

  // genSplit follows Go's strings.genSplit: at most n pieces (all if
  // n < 0), each keeping the separator if save is set. An empty separator
  // splits into characters (Go's explode).
  function genSplit(s, sep, save, n) {
    if (n === 0) return [];
    if (sep === "") {
      const cs = Array.from(s);
      if (n < 0 || n > cs.length) n = cs.length;
      const out = cs.slice(0, Math.max(n - 1, 0));
      if (n > 0) out.push(cs.slice(n - 1).join(""));
      return out;
    }
    if (n < 0) n = count(s, sep) + 1;
    const out = [];
    while (out.length < n - 1) {
      const m = s.indexOf(sep);
      if (m < 0) break;
      out.push(s.slice(0, save ? m + sep.length : m));
      s = s.slice(m + sep.length);
    }
    out.push(s);
    return out;
  }

  // fieldsFunc follows Go's strings.FieldsFunc: the runs of characters f
  // rejects, calling f once per character, in order.
  function fieldsFunc(s, f) {
    const out = [];
    let start = -1;
    for (let i = 0; i < s.length;) {
      const cp = s.codePointAt(i);
      if (f(cp)) {
        if (start >= 0) out.push(s.slice(start, i));
        start = -1;
      } else if (start < 0) {
        start = i;
      }
      i += width(cp);
    }
    if (start >= 0) out.push(s.slice(start));
    return out;
  }

  // replace follows Go's strings.Replace, in UTF-16 indexes.
  function replace(s, old, nw, n) {
    if (old === nw || n === 0) return s;
    const m = count(s, old);
    if (m === 0) return s;
    if (n < 0 || m < n) n = m;
    let out = "", start = 0;
    for (let i = 0; i < n; i++) {
      let j = start;
      if (old === "") {
        if (i > 0) j += width(s.codePointAt(start));
      } else {
        j = s.indexOf(old, start);
      }
      out += s.slice(start, j) + nw;
      start = j + old.length;
    }
    return out + s.slice(start);
  }

  // unitIndex converts byte offset b of s to a UTF-16 index, or -1 if b
  // is inside a character.
  function unitIndex(s, b) {
    let n = 0, i = 0;
    while (n < b && i < s.length) {
      const cp = s.codePointAt(i);
      n += cp < 0x80 ? 1 : cp < 0x800 ? 2 : cp < 0x10000 ? 3 : 4;
      i += width(cp);
    }
    return n === b ? i : -1;
  }

  // slice is s[start:end] in UTF-8 bytes; it never cuts a character.
  function slice(s, start, end) {
    const len = utf8Len(s);
    if (start < 0 || end > len || start > end) {
      throw new Fault("RangeError", `bounds [${start}:${end}] are out of range for a string of ${len} bytes`);
    }
    const i = unitIndex(s, start), j = unitIndex(s, end);
    if (i < 0) throw new Fault("RangeError", `byte offset ${start} is inside a character`);
    if (j < 0) throw new Fault("RangeError", `byte offset ${end} is inside a character`);
    return s.slice(i, j);
  }

  // utf8 encodes and decodes for string.bytes and string.fromBytes; the
  // decoder matches std:fs's readFile (WHATWG UTF-8, the BOM kept).
  let utf8Encoder = null;
  let utf8Decoder = null;
  const string = {
    cut: (s, separator) => {
      const i = s.indexOf(separator);
      return i < 0 ? { before: s, after: "", found: false } :
        { before: s.slice(0, i), after: s.slice(i + separator.length), found: true };
    },
    builder: () => ({ chunks: [], len: 0 }),
    writeString: (builder, value) => { builder.chunks.push(value); builder.len += utf8Len(value); },
    builderString: builder => builder.chunks.join(""),
    builderLen: builder => builder.len,
    resetBuilder: builder => { builder.chunks.length = 0; builder.len = 0; },
    replacer: values => {
      if (values.length % 2 !== 0) throw new Fault("ArgumentError", "replacer needs an even number of strings");
      return values.slice();
    },
    replaceWith: (pairs, s) => {
      let result = "", previousEmpty = false;
      for (let offset = 0; offset <= s.length;) {
        let matched = false;
        for (let i = 0; i < pairs.length; i += 2) {
          const old = pairs[i];
          if ((old === "" && previousEmpty) || !s.startsWith(old, offset)) continue;
          result += pairs[i + 1];
          offset += old.length;
          previousEmpty = old === "";
          matched = true;
          break;
        }
        if (matched) continue;
        if (offset === s.length) break;
        const count = width(s.codePointAt(offset));
        result += s.slice(offset, offset + count);
        offset += count;
        previousEmpty = false;
      }
      return result;
    },
    bytes(s) {
      if (utf8Encoder === null) utf8Encoder = new TextEncoder();
      return Array.from(utf8Encoder.encode(s));
    },
    fromBytes(b) {
      if (utf8Decoder === null) utf8Decoder = new TextDecoder("utf-8", { ignoreBOM: true });
      return utf8Decoder.decode(Uint8Array.from(b));
    },
    clone: (s) => s,
    compare(a, b) {
      const n = Math.min(a.length, b.length);
      for (let i = 0; i < n; i++) {
        const x = a.charCodeAt(i), y = b.charCodeAt(i);
        if (x !== y) return fixup(x) < fixup(y) ? -1 : 1;
      }
      return a.length === b.length ? 0 : a.length < b.length ? -1 : 1;
    },
    contains: (s, sub) => s.includes(sub),
    containsAny: (s, chars) => indexAny(s, chars, false) >= 0,
    containsFunc: (s, f) => indexFunc(s, f, false) >= 0,
    containsRune: (s, c) => s.includes(String.fromCodePoint(c)),
    count,
    equalFold(s, t) {
      const a = codePoints(s), b = codePoints(t), f = fold();
      if (a.length !== b.length) return false;
      const canon = (cp) => (f.has(cp) ? f.get(cp) : cp);
      return a.every((cp, i) => cp === b[i] || canon(cp) === canon(b[i]));
    },
    fields: (s) => fieldsFunc(s, spaces),
    fieldsFunc,
    hasPrefix: (s, p) => s.startsWith(p),
    hasSuffix: (s, p) => s.endsWith(p),
    index: (s, sub) => byteIndex(s, s.indexOf(sub)),
    indexAny: (s, chars) => indexAny(s, chars, false),
    indexFunc: (s, f) => indexFunc(s, f, false),
    indexRune: (s, c) => byteIndex(s, s.indexOf(String.fromCodePoint(c))),
    join: (elems, sep) => elems.join(sep),
    lastIndex: (s, sub) => byteIndex(s, s.lastIndexOf(sub)),
    lastIndexAny: (s, chars) => indexAny(s, chars, true),
    lastIndexFunc: (s, f) => indexFunc(s, f, true),
    map: (f, s) => Array.from(s, (c) => String.fromCodePoint(f(c.codePointAt(0)))).join(""),
    len: (s) => utf8Len(s),
    repeat(s, n) {
      if (n < 0) throw new Error("strings: negative Repeat count");
      return s.repeat(n);
    },
    replace,
    replaceAll: (s, old, nw) => replace(s, old, nw, -1),
    runeCount: (s) => codePoints(s).length,
    slice,
    split: (s, sep) => genSplit(s, sep, false, -1),
    splitAfter: (s, sep) => genSplit(s, sep, true, -1),
    splitAfterN: (s, sep, n) => genSplit(s, sep, true, n),
    splitN: (s, sep, n) => genSplit(s, sep, false, n),
    toLower: (s) => mapCase(s, lower),
    toTitle: (s) => mapCase(s, title),
    toUpper: (s) => mapCase(s, upper),
    // RuneScript strings are always valid UTF-8, so there is nothing to
    // replace.
    toValidUTF8: (s, _replacement) => s,
    trim: (s, chars) => (s === "" || chars === "" ? s : trimRight(trimLeft(s, cutset(chars)), cutset(chars))),
    trimLeft: (s, chars) => (s === "" || chars === "" ? s : trimLeft(s, cutset(chars))),
    trimPrefix: (s, p) => (s.startsWith(p) ? s.slice(p.length) : s),
    trimRight: (s, chars) => (s === "" || chars === "" ? s : trimRight(s, cutset(chars))),
    trimSpace: (s) => trimRight(trimLeft(s, spaces), spaces),
    trimFunc: (s, f) => trimRight(trimLeft(s, f), f),
    trimLeftFunc: (s, f) => trimLeft(s, f),
    trimRightFunc: (s, f) => trimRight(s, f),
    trimSuffix: (s, p) => (p !== "" && s.endsWith(p) ? s.slice(0, s.length - p.length) : s),
  };
  std.string = string;

  //@end

  //@section math
  // ---- std:math (OQ-MATH-01) ----
  //
  // Each function computes exactly what Go's math package computes, so
  // results are bit-identical with the interpreter. Host functions are
  // used only where IEEE 754 defines the result exactly (sqrt, floor, ...);
  // the others follow Go's code. A NaN's sign is never observable.

  const F64 = new Float64Array(1);
  const U32 = new Uint32Array(F64.buffer);
  const LO = new Uint8Array(new Uint16Array([1]).buffer)[0] === 1 ? 0 : 1;
  const HI = 1 - LO;

  function signbit(x) {
    if (x !== x) return false;
    F64[0] = x;
    return U32[HI] >>> 31 === 1;
  }

  // nextafter follows Go's Nextafter: the next float64 after x toward y.
  function nextafter(x, y) {
    if (x !== x || y !== y) return NaN;
    if (x === y) return x;
    if (x === 0) {
      U32[LO] = 1;
      U32[HI] = 0;
      return y < 0 ? -F64[0] : F64[0];
    }
    F64[0] = x;
    if ((y > x) === (x > 0)) { // away from zero: the bits grow
      U32[LO] = (U32[LO] + 1) >>> 0;
      if (U32[LO] === 0) U32[HI] = (U32[HI] + 1) >>> 0;
    } else {
      if (U32[LO] === 0) U32[HI] = (U32[HI] - 1) >>> 0;
      U32[LO] = (U32[LO] - 1) >>> 0;
    }
    return F64[0];
  }

  // remainder follows Go's Remainder (IEEE 754 remainder).
  function remainder(x, y) {
    const Tiny = 4.45014771701440276618e-308, HalfMax = Number.MAX_VALUE / 2;
    if (x !== x || y !== y || x === Infinity || x === -Infinity || y === 0) return NaN;
    if (y === Infinity || y === -Infinity) return x;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    if (y < 0) y = -y;
    if (x === y) return sign ? -0 : 0;
    if (y <= HalfMax) x = x % (y + y); // Go's Mod, which is exact like %
    if (y < Tiny) {
      if (x + x > y) {
        x -= y;
        if (x + x >= y) x -= y;
      }
    } else {
      const yHalf = 0.5 * y;
      if (x > yHalf) {
        x -= y;
        if (x >= yHalf) x -= y;
      }
    }
    return sign ? -x : x;
  }

  // ---- transcendental functions: a port of internal/fmath ----
  //
  // internal/fmath is Go's own pure-Go code for these functions (see its
  // LICENSE-GO); this is a line-by-line port, so both targets compute the
  // same bits. JavaScript never fuses multiply-adds, matching fmath's
  // guarded products. Constants that Go folds exactly (4/Pi, 1/Ln10, ...)
  // are written as Go's float64 values, not recomputed here.

  const M64 = 0xFFFFFFFFFFFFFFFFn;
  function bitsOf(x) {
    F64[0] = x;
    return (BigInt(U32[HI]) << 32n) | BigInt(U32[LO]);
  }
  function fromBits(b) {
    b = BigInt.asUintN(64, b);
    U32[HI] = Number(b >> 32n);
    U32[LO] = Number(b & 0xFFFFFFFFn);
    return F64[0];
  }
  const PI = 3.141592653589793;
  const PI2 = 1.5707963267948966;
  const PI4 = 0.7853981633974483;
  const FOUR_OVER_PI = 1.2732395447351628;
  const THREE_PI4 = 2.356194490192345;
  const LN2 = 0.6931471805599453;
  const INV_LN2 = 1.4426950408889634;
  const INV_LN10 = 0.4342944819032518;
  const SQRT2_2 = 0.7071067811865476;
  const SMALLEST_NORMAL = 2.2250738585072014e-308;
  const isInf = (x) => x === Infinity || x === -Infinity;
  const copysign0 = (f, s) => (signbit(s) ? -Math.abs(f) : Math.abs(f));

  function normalize(x) {
    return Math.abs(x) < SMALLEST_NORMAL ? [x * 4503599627370496, -52] : [x, 0];
  }
  function frexp(f) {
    if (f === 0 || isInf(f) || f !== f) return [f, 0];
    let exp;
    [f, exp] = normalize(f);
    let x = bitsOf(f);
    exp += Number((x >> 52n) & 0x7FFn) - 1023 + 1;
    x &= ~(0x7FFn << 52n);
    x |= 1022n << 52n;
    return [fromBits(x), exp];
  }
  function ldexp(frac, exp) {
    if (frac === 0 || isInf(frac) || frac !== frac) return frac;
    let e;
    [frac, e] = normalize(frac);
    exp += e;
    let x = bitsOf(frac);
    exp += Number((x >> 52n) & 0x7FFn) - 1023;
    if (exp < -1075) return copysign0(0, frac);
    if (exp > 1023) return frac < 0 ? -Infinity : Infinity;
    let m = 1;
    if (exp < -1022) {
      exp += 53;
      m = 1.1102230246251565e-16; // 1 / (1 << 53)
    }
    x &= ~(0x7FFn << 52n);
    x |= BigInt(exp + 1023) << 52n;
    return m * fromBits(x);
  }
  function modf(f) {
    if (f < 1) {
      if (f < 0) {
        const [i, fr] = modf(-f);
        return [-i, -fr];
      }
      if (f === 0) return [f, f];
      return [0, f];
    }
    let x = bitsOf(f);
    const e = Number((x >> 52n) & 0x7FFn) - 1023;
    if (e < 52) x &= ~((1n << BigInt(52 - e)) - 1n);
    const i = fromBits(x);
    return [i, f - i];
  }

  const MPI4 = [
    0x0000000000000001n, 0x45f306dc9c882a53n, 0xf84eafa3ea69bb81n, 0xb6c52b3278872083n,
    0xfca2c757bd778ac3n, 0x6e48dc74849ba5c0n, 0x0c925dd413a32439n, 0xfc3bd63962534e7dn,
    0xd1046bea5d768909n, 0xd338e04d68befc82n, 0x7323ac7306a673e9n, 0x3908bf177bf25076n,
    0x3ff12fffbc0b301fn, 0xde5e2316b414da3en, 0xda6cfd9e4f96136en, 0x9e8c7ecd3cbfd45an,
    0xea4f758fd7cbe2f6n, 0x7a0e73ef14a525d4n, 0xd7f6bf623f1aba10n, 0xac06608df8f6d757n,
  ];
  const REDUCE_THRESHOLD = 536870912; // 1 << 29
  // trigReduce is Payne-Hanek reduction of a large x to an octant j and
  // z in [0, Pi/4), with 128-bit integer arithmetic as in Go.
  function trigReduce(x) {
    if (x < PI4) return [0, x];
    let ix = bitsOf(x);
    const exp = Number((ix >> 52n) & 0x7FFn) - 1023 - 52;
    ix &= ~(0x7FFn << 52n);
    ix |= 1n << 52n;
    const digit = Math.floor((exp + 61) / 64), bs = BigInt((exp + 61) % 64);
    const word = (d) => ((MPI4[d] << bs) & M64) | (MPI4[d + 1] >> (64n - bs));
    const z0 = word(digit), z1 = word(digit + 1), z2 = word(digit + 2);
    const z2hi = (z2 * ix) >> 64n;
    const p1 = z1 * ix;
    const z1hi = p1 >> 64n, z1lo = p1 & M64;
    const z0lo = (z0 * ix) & M64;
    const sum = z1lo + z2hi;
    const lo = sum & M64, c = sum >> 64n;
    let hi = (z0lo + z1hi + c) & M64;
    let j = hi >> 61n;
    hi = ((hi << 3n) & M64) | (lo >> 61n);
    const lz = hi === 0n ? 64 : 64 - hi.toString(2).length;
    const e = BigInt(1023 - (lz + 1));
    hi = ((hi << BigInt(lz + 1)) & M64) | (lo >> BigInt(64 - (lz + 1)));
    hi >>= 12n;
    hi |= e << 52n;
    let z = fromBits(hi);
    if ((j & 1n) === 1n) {
      j = (j + 1n) & 7n;
      z--;
    }
    return [Number(j), z * PI4];
  }

  const SIN = [1.58962301576546568060e-10, -2.50507477628578072866e-8, 2.75573136213857245213e-6,
    -1.98412698295895385996e-4, 8.33333333332211858878e-3, -1.66666666666666307295e-1];
  const COS = [-1.13585365213876817300e-11, 2.08757008419747316778e-9, -2.75573141792967388112e-7,
    2.48015872888517045348e-5, -1.38888888888730564116e-3, 4.16666666666665929218e-2];
  const PI4A = 7.85398125648498535156e-1;
  const PI4B = 3.77489470793079817668e-8;
  const PI4C = 2.69515142907905952645e-15;
  const sinPoly = (z, zz) => z + z * zz * ((((((SIN[0] * zz) + SIN[1]) * zz + SIN[2]) * zz + SIN[3]) * zz + SIN[4]) * zz + SIN[5]);
  const cosPoly = (zz) => 1.0 - 0.5 * zz + zz * zz * ((((((COS[0] * zz) + COS[1]) * zz + COS[2]) * zz + COS[3]) * zz + COS[4]) * zz + COS[5]);
  // octant reduces |x| below the threshold as Go does.
  function octant(x) {
    if (x >= REDUCE_THRESHOLD) return trigReduce(x);
    let j = Math.trunc(x * FOUR_OVER_PI), y = j;
    if (j & 1) {
      j++;
      y++;
    }
    j &= 7;
    return [j, ((x - y * PI4A) - y * PI4B) - y * PI4C];
  }
  function cos(x) {
    if (x !== x || isInf(x)) return NaN;
    let sign = false;
    x = Math.abs(x);
    let [j, z] = octant(x);
    if (j > 3) {
      j -= 4;
      sign = !sign;
    }
    if (j > 1) sign = !sign;
    const zz = z * z;
    const y = j === 1 || j === 2 ? sinPoly(z, zz) : cosPoly(zz);
    return sign ? -y : y;
  }
  function sin(x) {
    if (x === 0 || x !== x) return x;
    if (isInf(x)) return NaN;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    let [j, z] = octant(x);
    if (j > 3) {
      sign = !sign;
      j -= 4;
    }
    const zz = z * z;
    const y = j === 1 || j === 2 ? cosPoly(zz) : sinPoly(z, zz);
    return sign ? -y : y;
  }
  const TANP = [-1.30936939181383777646e4, 1.15351664838587416140e6, -1.79565251976484877988e7];
  const TANQ = [1.0, 1.36812963470692954678e4, -1.32089234440210967447e6, 2.50083801823357915839e7, -5.38695755929454629881e7];
  function tan(x) {
    if (x === 0 || x !== x) return x;
    if (isInf(x)) return NaN;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    let j, z;
    if (x >= REDUCE_THRESHOLD) {
      [j, z] = trigReduce(x);
    } else {
      j = Math.trunc(x * FOUR_OVER_PI);
      let y = j;
      if (j & 1) {
        j++;
        y++;
      }
      z = ((x - y * PI4A) - y * PI4B) - y * PI4C;
    }
    const zz = z * z;
    let y;
    if (zz > 1e-14) {
      y = z + z * (zz * (((TANP[0] * zz) + TANP[1]) * zz + TANP[2]) / ((((zz + TANQ[1]) * zz + TANQ[2]) * zz + TANQ[3]) * zz + TANQ[4]));
    } else {
      y = z;
    }
    if (j & 2) y = -1 / y;
    return sign ? -y : y;
  }

  function xatan(x) {
    const P0 = -8.750608600031904122785e-01, P1 = -1.615753718733365076637e+01, P2 = -7.500855792314704667340e+01,
      P3 = -1.228866684490136173410e+02, P4 = -6.485021904942025371773e+01, Q0 = +2.485846490142306297962e+01,
      Q1 = +1.650270098316988542046e+02, Q2 = +4.328810604912902668951e+02, Q3 = +4.853903996359136964868e+02,
      Q4 = +1.945506571482613964425e+02;
    let z = x * x;
    z = z * ((((P0 * z + P1) * z + P2) * z + P3) * z + P4) / (((((z + Q0) * z + Q1) * z + Q2) * z + Q3) * z + Q4);
    return x * z + x;
  }
  function satan(x) {
    const Morebits = 6.123233995736765886130e-17, Tan3pio8 = 2.41421356237309504880;
    if (x <= 0.66) return xatan(x);
    if (x > Tan3pio8) return PI2 - xatan(1 / x) + Morebits;
    return PI4 + xatan((x - 1) / (x + 1)) + 0.5 * Morebits;
  }
  function atan(x) {
    if (x === 0) return x;
    return x > 0 ? satan(x) : -satan(-x);
  }
  function asin(x) {
    if (x === 0) return x;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    if (x > 1) return NaN;
    let temp = Math.sqrt(1 - x * x);
    temp = x > 0.7 ? PI2 - satan(temp / x) : satan(x / temp);
    return sign ? -temp : temp;
  }
  const acos = (x) => PI2 - asin(x);
  function atan2(y, x) {
    if (y !== y || x !== x) return NaN;
    if (y === 0) return x >= 0 && !signbit(x) ? copysign0(0, y) : copysign0(PI, y);
    if (x === 0) return copysign0(PI2, y);
    if (isInf(x)) {
      if (x === Infinity) return isInf(y) ? copysign0(PI4, y) : copysign0(0, y);
      return isInf(y) ? copysign0(THREE_PI4, y) : copysign0(PI, y);
    }
    if (isInf(y)) return copysign0(PI2, y);
    const q = atan(y / x);
    if (x < 0) return q <= 0 ? q + PI : q - PI;
    return q;
  }

  function expmulti(hi, lo, k) {
    const P1 = 1.66666666666666657415e-01, P2 = -2.77777777770155933842e-03, P3 = 6.61375632143793436117e-05,
      P4 = -1.65339022054652515390e-06, P5 = 4.13813679705723846039e-08;
    const r = hi - lo, t = r * r;
    const c = r - t * (P1 + t * (P2 + t * (P3 + t * (P4 + t * P5))));
    const y = 1 - ((lo - (r * c) / (2 - c)) - hi);
    return ldexp(y, k);
  }
  const LN2HI = 6.93147180369123816490e-01;
  const LN2LO = 1.90821492927058770002e-10;
  function exp(x) {
    const Log2e = 1.44269504088896338700e+00, Overflow = 7.09782712893383973096e+02,
      Underflow = -7.45133219101941108420e+02, NearZero = 3.725290298461914e-09; // 1 / (1 << 28)
    if (x !== x || x === Infinity) return x;
    if (x === -Infinity) return 0;
    if (x > Overflow) return Infinity;
    if (x < Underflow) return 0;
    if (-NearZero < x && x < NearZero) return 1 + x;
    let k = 0;
    if (x < 0) k = Math.trunc(Log2e * x - 0.5);
    else if (x > 0) k = Math.trunc(Log2e * x + 0.5);
    return expmulti(x - k * LN2HI, k * LN2LO, k);
  }
  function exp2(x) {
    const Overflow = 1.0239999999999999e+03, Underflow = -1.0740e+03;
    if (x !== x || x === Infinity) return x;
    if (x === -Infinity) return 0;
    if (x > Overflow) return Infinity;
    if (x < Underflow) return 0;
    let k = 0;
    if (x > 0) k = Math.trunc(x + 0.5);
    else if (x < 0) k = Math.trunc(x - 0.5);
    const t = x - k;
    return expmulti(t * LN2HI, -t * LN2LO, k);
  }
  function expm1(x) {
    const Othreshold = 7.09782712893383973096e+02, Ln2X56 = 3.88162421113569373274e+01,
      Ln2HalfX3 = 1.03972077083991796413e+00, Ln2Half = 3.46573590279972654709e-01,
      InvLn2 = 1.44269504088896338700e+00, Tiny = 5.551115123125783e-17, // 1 / (1 << 54)
      Q1 = -3.33333333333331316428e-02, Q2 = 1.58730158725481460165e-03, Q3 = -7.93650757867487942473e-05,
      Q4 = 4.00821782732936239552e-06, Q5 = -2.01099218183624371326e-07;
    if (x === Infinity || x !== x) return x;
    if (x === -Infinity) return -1;
    let absx = x, sign = false;
    if (x < 0) {
      absx = -absx;
      sign = true;
    }
    if (absx >= Ln2X56) {
      if (sign) return -1;
      if (absx >= Othreshold) return Infinity;
    }
    let c = 0, k = 0;
    if (absx > Ln2Half) {
      let hi, lo;
      if (absx < Ln2HalfX3) {
        if (!sign) {
          hi = x - LN2HI;
          lo = LN2LO;
          k = 1;
        } else {
          hi = x + LN2HI;
          lo = -LN2LO;
          k = -1;
        }
      } else {
        k = !sign ? Math.trunc(InvLn2 * x + 0.5) : Math.trunc(InvLn2 * x - 0.5);
        hi = x - k * LN2HI;
        lo = k * LN2LO;
      }
      x = hi - lo;
      c = (hi - x) - lo;
    } else if (absx < Tiny) {
      return x;
    }
    const hfx = 0.5 * x, hxs = x * hfx;
    const r1 = 1 + hxs * (Q1 + hxs * (Q2 + hxs * (Q3 + hxs * (Q4 + hxs * Q5))));
    let t = 3 - r1 * hfx;
    let e = hxs * ((r1 - t) / (6.0 - x * t));
    if (k === 0) return x - (x * e - hxs);
    e = (x * (e - c) - c);
    e -= hxs;
    const addExp = (y) => fromBits(bitsOf(y) + (BigInt.asUintN(64, BigInt(k)) << 52n));
    if (k === -1) return 0.5 * (x - e) - 0.5;
    if (k === 1) return x < -0.25 ? -2 * (e - (x + 0.5)) : 1 + 2 * (x - e);
    if (k <= -2 || k > 56) return addExp(1 - (e - x)) - 1;
    if (k < 20) {
      t = fromBits(0x3ff0000000000000n - (0x20000000000000n >> BigInt(k)));
      return addExp(t - (e - x));
    }
    t = fromBits(BigInt(0x3ff - k) << 52n);
    let y = x - (e + t);
    y++;
    return addExp(y);
  }

  function log(x) {
    const L1 = 6.666666666666735130e-01, L2 = 3.999999999940941908e-01, L3 = 2.857142874366239149e-01,
      L4 = 2.222219843214978396e-01, L5 = 1.818357216161805012e-01, L6 = 1.531383769920937332e-01,
      L7 = 1.479819860511658591e-01;
    if (x !== x || x === Infinity) return x;
    if (x < 0) return NaN;
    if (x === 0) return -Infinity;
    let [f1, ki] = frexp(x);
    if (f1 < SQRT2_2) {
      f1 *= 2;
      ki--;
    }
    const f = f1 - 1, k = ki;
    const s = f / (2 + f), s2 = s * s, s4 = s2 * s2;
    const t1 = s2 * (L1 + s4 * (L3 + s4 * (L5 + s4 * L7)));
    const t2 = s4 * (L2 + s4 * (L4 + s4 * L6));
    const R = t1 + t2, hfsq = 0.5 * f * f;
    return k * LN2HI - ((hfsq - (s * (hfsq + R) + k * LN2LO)) - f);
  }
  const log10 = (x) => log(x) * INV_LN10;
  function log2(x) {
    const [frac, exp] = frexp(x);
    if (frac === 0.5) return exp - 1;
    return log(frac) * INV_LN2 + exp;
  }
  function log1p(x) {
    const Sqrt2M1 = 4.142135623730950488017e-01, Sqrt2HalfM1 = -2.928932188134524755992e-01,
      Small = 1.862645149230957e-09, Tiny = 5.551115123125783e-17, Two53 = 9007199254740992,
      Lp1 = 6.666666666666735130e-01, Lp2 = 3.999999999940941908e-01, Lp3 = 2.857142874366239149e-01,
      Lp4 = 2.222219843214978396e-01, Lp5 = 1.818357216161805012e-01, Lp6 = 1.531383769920937332e-01,
      Lp7 = 1.479819860511658591e-01;
    if (x < -1 || x !== x) return NaN;
    if (x === -1) return -Infinity;
    if (x === Infinity) return Infinity;
    const absx = Math.abs(x);
    let f = 0, iu = 0n, k = 1;
    if (absx < Sqrt2M1) {
      if (absx < Small) {
        if (absx < Tiny) return x;
        return x - x * x * 0.5;
      }
      if (x > Sqrt2HalfM1) {
        k = 0;
        f = x;
        iu = 1n;
      }
    }
    let c = 0;
    if (k !== 0) {
      let u;
      if (absx < Two53) {
        u = 1.0 + x;
        iu = bitsOf(u);
        k = Number(iu >> 52n) - 1023;
        c = k > 0 ? 1.0 - (u - x) : x - (u - 1.0);
        c /= u;
      } else {
        u = x;
        iu = bitsOf(u);
        k = Number(iu >> 52n) - 1023;
        c = 0;
      }
      iu &= 0x000fffffffffffffn;
      if (iu < 0x0006a09e667f3bcdn) {
        u = fromBits(iu | 0x3ff0000000000000n);
      } else {
        k++;
        u = fromBits(iu | 0x3fe0000000000000n);
        iu = (0x0010000000000000n - iu) >> 2n;
      }
      f = u - 1.0;
    }
    const hfsq = 0.5 * f * f;
    if (iu === 0n) {
      if (f === 0) {
        if (k === 0) return 0;
        c += k * LN2LO;
        return k * LN2HI + c;
      }
      const R = hfsq * (1.0 - 0.66666666666666666 * f);
      if (k === 0) return f - R;
      return k * LN2HI - ((R - (k * LN2LO + c)) - f);
    }
    const s = f / (2.0 + f), z = s * s;
    const R = z * (Lp1 + z * (Lp2 + z * (Lp3 + z * (Lp4 + z * (Lp5 + z * (Lp6 + z * Lp7))))));
    if (k === 0) return f - (hfsq - s * (hfsq + R));
    return k * LN2HI - ((hfsq - (s * (hfsq + R) + (k * LN2LO + c))) - f);
  }

  function sinh(x) {
    const P0 = -0.6307673640497716991184787251e+6, P1 = -0.8991272022039509355398013511e+5,
      P2 = -0.2894211355989563807284660366e+4, P3 = -0.2630563213397497062819489e+2,
      Q0 = -0.6307673640497716991212077277e+6, Q1 = 0.1521517378790019070696485176e+5,
      Q2 = -0.173678953558233699533450911e+3;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    let temp;
    if (x > 21) {
      temp = exp(x) * 0.5;
    } else if (x > 0.5) {
      const ex = exp(x);
      temp = (ex - 1 / ex) * 0.5;
    } else {
      const sq = x * x;
      temp = (((P3 * sq + P2) * sq + P1) * sq + P0) * x;
      temp = temp / (((sq + Q2) * sq + Q1) * sq + Q0);
    }
    return sign ? -temp : temp;
  }
  function cosh(x) {
    x = Math.abs(x);
    if (x > 21) return exp(x) * 0.5;
    const ex = exp(x);
    return (ex + 1 / ex) * 0.5;
  }
  const TANHP = [-9.64399179425052238628e-1, -9.92877231001918586564e1, -1.61468768441708447952e3];
  const TANHQ = [1.12811678491632931402e2, 2.23548839060100448583e3, 4.84406305325125486048e3];
  function tanh(x) {
    const MAXLOG = 8.8029691931113054295988e+01;
    let z = Math.abs(x);
    if (z > 0.5 * MAXLOG) return x < 0 ? -1 : 1;
    if (z >= 0.625) {
      const s = exp(2 * z);
      z = 1 - 2 / (s + 1);
      return x < 0 ? -z : z;
    }
    if (x === 0) return x;
    const s = x * x;
    return x + x * s * ((TANHP[0] * s + TANHP[1]) * s + TANHP[2]) / (((s + TANHQ[0]) * s + TANHQ[1]) * s + TANHQ[2]);
  }
  function asinh(x) {
    const Ln2 = 6.93147180559945286227e-01, NearZero = 3.725290298461914e-09, Large = 268435456;
    if (x !== x || isInf(x)) return x;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    let temp;
    if (x > Large) temp = log(x) + Ln2;
    else if (x > 2) temp = log(2 * x + 1 / (Math.sqrt(x * x + 1) + x));
    else if (x < NearZero) temp = x;
    else temp = log1p(x + x * x / (1 + Math.sqrt(1 + x * x)));
    return sign ? -temp : temp;
  }
  function acosh(x) {
    const Large = 268435456;
    if (x < 1 || x !== x) return NaN;
    if (x === 1) return 0;
    if (x >= Large) return log(x) + LN2;
    if (x > 2) return log(2 * x - 1 / (x + Math.sqrt(x * x - 1)));
    const t = x - 1;
    return log1p(t + Math.sqrt(2 * t + t * t));
  }
  function atanh(x) {
    const NearZero = 3.725290298461914e-09;
    if (x < -1 || x > 1 || x !== x) return NaN;
    if (x === 1) return Infinity;
    if (x === -1) return -Infinity;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    let temp;
    if (x < NearZero) {
      temp = x;
    } else if (x < 0.5) {
      temp = x + x;
      temp = 0.5 * log1p(temp + temp * x / (1 - x));
    } else {
      temp = 0.5 * log1p((x + x) / (1 - x));
    }
    return sign ? -temp : temp;
  }
  function cbrt(x) {
    const B1 = 715094163n, B2 = 696219795n, C = 5.42857142857142815906e-01, D = -7.05306122448979611050e-01,
      E = 1.41428571428571436819e+00, F = 1.60714285714285720630e+00, G = 3.57142857142857150787e-01;
    if (x === 0 || x !== x || isInf(x)) return x;
    let sign = false;
    if (x < 0) {
      x = -x;
      sign = true;
    }
    let t = fromBits(bitsOf(x) / 3n + (B1 << 32n));
    if (x < SMALLEST_NORMAL) {
      t = 18014398509481984; // 1 << 54
      t *= x;
      t = fromBits(bitsOf(t) / 3n + (B2 << 32n));
    }
    let r = t * t / x;
    let s = C + r * t;
    t *= G + F / (s + E + D / s);
    t = fromBits((bitsOf(t) & (0xFFFFFFFFCn << 28n)) + (1n << 30n));
    s = t * t;
    r = x / s;
    const w = t + t;
    r = (r - t) / (w + r);
    t = t + t * r;
    return sign ? -t : t;
  }
  function isOddInt(x) {
    if (Math.abs(x) >= 9007199254740992) return false;
    const [xi, xf] = modf(x);
    return xf === 0 && (BigInt(xi) & 1n) === 1n;
  }
  function pow(x, y) {
    if (y === 0 || x === 1) return 1;
    if (y === 1) return x;
    if (x !== x || y !== y) return NaN;
    if (x === 0) {
      if (y < 0) return signbit(x) && isOddInt(y) ? -Infinity : Infinity;
      if (y > 0) return signbit(x) && isOddInt(y) ? x : 0;
    } else if (isInf(y)) {
      if (x === -1) return 1;
      if ((Math.abs(x) < 1) === (y === Infinity)) return 0;
      return Infinity;
    } else if (isInf(x)) {
      if (x === -Infinity) return pow(1 / x, -y);
      if (y < 0) return 0;
      if (y > 0) return Infinity;
    } else if (y === 0.5) {
      return Math.sqrt(x);
    } else if (y === -0.5) {
      return 1 / Math.sqrt(x);
    }
    let [yi, yf] = modf(Math.abs(y));
    if (yf !== 0 && x < 0) return NaN;
    if (yi >= 9223372036854775808) {
      if (x === -1) return 1;
      if ((Math.abs(x) < 1) === (y > 0)) return 0;
      return Infinity;
    }
    let a1 = 1.0, ae = 0;
    if (yf !== 0) {
      if (yf > 0.5) {
        yf--;
        yi++;
      }
      a1 = exp(yf * log(x));
    }
    let [x1, xe] = frexp(x);
    for (let i = BigInt(yi); i !== 0n; i >>= 1n) {
      if (xe < -4096 || 4096 < xe) {
        ae += xe;
        break;
      }
      if ((i & 1n) === 1n) {
        a1 *= x1;
        ae += xe;
      }
      x1 *= x1;
      xe <<= 1;
      if (x1 < 0.5) {
        x1 += x1;
        xe--;
      }
    }
    if (y < 0) {
      a1 = 1 / a1;
      ae = -ae;
    }
    return ldexp(a1, ae);
  }
  function hypot(p, q) {
    p = Math.abs(p);
    q = Math.abs(q);
    if (p === Infinity || q === Infinity) return Infinity;
    if (p !== p || q !== q) return NaN;
    if (p < q) [p, q] = [q, p];
    if (p === 0) return 0;
    q = q / p;
    return p * Math.sqrt(1 + q * q);
  }

  const math = {
    sin,
    cos,
    tan,
    asin,
    acos,
    atan,
    atan2,
    sinh,
    cosh,
    tanh,
    asinh,
    acosh,
    atanh,
    exp,
    exp2,
    expm1,
    log,
    log10,
    log2,
    log1p,
    cbrt,
    pow,
    hypot,
    ldexp,
    absInt: (x) => (x < 0 ? -x : x),
    minInt: (x, y) => Math.min(x, y),
    maxInt: (x, y) => Math.max(x, y),
    clampInt(x, lo, hi) {
      if (lo > hi) throw new Fault("ArgumentError", "lo is greater than hi");
      return Math.min(Math.max(x, lo), hi);
    },
    abs: Math.abs,
    ceil: Math.ceil,
    floor: Math.floor,
    trunc: Math.trunc,
    sqrt: Math.sqrt,
    // round: half away from zero. x - trunc(x) is exact.
    round(x) {
      const t = Math.trunc(x);
      return Math.abs(x - t) >= 0.5 ? t + Math.sign(x) : t;
    },
    roundToEven(x) {
      const t = Math.trunc(x), d = Math.abs(x - t);
      return d > 0.5 || (d === 0.5 && t % 2 !== 0) ? t + Math.sign(x) : t;
    },
    // Go's Max and Min: an infinity wins over NaN, and +0 > -0.
    max(x, y) {
      if (x === Infinity || y === Infinity) return Infinity;
      if (x !== x || y !== y) return NaN;
      if (x === 0 && x === y) return signbit(x) ? y : x;
      return x > y ? x : y;
    },
    min(x, y) {
      if (x === -Infinity || y === -Infinity) return -Infinity;
      if (x !== x || y !== y) return NaN;
      if (x === 0 && x === y) return signbit(x) ? x : y;
      return x < y ? x : y;
    },
    mod: (x, y) => x % y, // exact, with Go's special cases
    remainder,
    dim(x, y) {
      const v = x - y;
      return v <= 0 ? 0 : v;
    },
    nextafter,
    copysign(x, s) {
      if (s !== s) s = 1;
      return signbit(s) ? -Math.abs(x) : Math.abs(x);
    },
    signbit,
    isInf: (x, sign) => (sign >= 0 && x === Infinity) || (sign <= 0 && x === -Infinity),
    inf: (sign) => (sign >= 0 ? Infinity : -Infinity),
    nan: () => NaN,
  };
  std.math = math;

  //@end

  // ---- the program's environment ----
  //
  // host is what a running program reaches outside itself, from run()'s
  // options: standard streams, arguments, environment variables, working
  // directory, platform, and a Node.js-style fs module. std:io,
  // std:process, std:fs, and std:path use it (stdlib.Env in Go).

  //@section host
  // decodeUTF8 turns bytes into a string, replacing invalid UTF-8 with
  // U+FFFD as the WHATWG Encoding Standard says (stdlib/utf8.go matches
  // it). A byte-order mark is kept, as in the interpreter.
  const decoder = new TextDecoder("utf-8", { ignoreBOM: true });
  const decodeUTF8 = (bytes) => decoder.decode(bytes);
  // isWindows is whether the program runs on Windows, which decides
  // std:path's platform rules.
  const isWindows = () => host.platform === "win32";
  //@end

  //@section io
  // Standard input is read in chunks of bytes; host.input.buf[host.input.pos..] are the bytes
  // read but not used yet.
  const RED = "\x1b[31m";
  const YELLOW = "\x1b[33m";
  const RESET = "\x1b[0m";
  // more makes a byte available, reporting false at the end of the input.
  function more() {
    while (host.input.pos >= host.input.buf.length) {
      if (host.input.end) return false;
      const chunk = host.readStdin();
      if (chunk === null || chunk.length === 0) {
        host.input.end = true;
        return false;
      }
      host.input.buf = chunk;
      host.input.pos = 0;
    }
    return true;
  }
  // takeUntilNewline returns the bytes up to and including the next "\n"
  // (or to the end of the input).
  function takeUntilNewline() {
    const parts = [];
    let total = 0;
    while (more()) {
      const nl = host.input.buf.indexOf(10, host.input.pos);
      const end = nl === -1 ? host.input.buf.length : nl + 1;
      parts.push(host.input.buf.subarray(host.input.pos, end));
      total += end - host.input.pos;
      host.input.pos = end;
      if (nl !== -1) break;
    }
    const out = new Uint8Array(total);
    let at = 0;
    for (const p of parts) {
      out.set(p, at);
      at += p.length;
    }
    return out;
  }
  const colorLine = (color, text) => host.stderr(host.color ? color + text + RESET + "\n" : text + "\n");
  const io = {
    print(s) { host.stdout(s); },
    error(s) { colorLine(RED, s); },
    warn(s) { colorLine(YELLOW, s); },
    readLine() {
      let s = decodeUTF8(takeUntilNewline());
      if (s.endsWith("\n")) s = s.slice(0, -1);
      if (s.endsWith("\r")) s = s.slice(0, -1);
      return s;
    },
    readAll() {
      const parts = [];
      while (more()) {
        parts.push(host.input.buf.subarray(host.input.pos));
        host.input.pos = host.input.buf.length;
      }
      const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
      let at = 0;
      for (const p of parts) {
        out.set(p, at);
        at += p.length;
      }
      return decodeUTF8(out);
    },
    streamReadInput(limit) {
      if (limit <= 0) throw new Fault("ArgumentError", "byte count must be positive");
      let available;
      try {
        available = more();
      } catch (e) {
        throw new Fault("Error", "cannot read standard input");
      }
      if (!available) return [];
      const input = host.input;
      const end = Math.min(input.pos + limit, input.buf.length);
      const bytes = Array.from(input.buf.subarray(input.pos, end));
      input.pos = end;
      return bytes;
    },
    streamCommonPrefix(a, startA, b, startB, length) {
      if (startA < 0 || startB < 0 || length < 0 || length > a.length - startA || length > b.length - startB)
        throw new Fault("RangeError", "byte range out of bounds");
      let i = 0;
      while (i < length && a[startA + i] === b[startB + i]) i++;
      return i;
    },
    streamCountByte(data, start, length, value) {
      if (start < 0 || length < 0 || length > data.length - start)
        throw new Fault("RangeError", "byte range out of bounds");
      let count = 0;
      for (let i = start; i < start + length; i++)
        if (data[i] === value) count++;
      return count;
    },
    streamWrite(bytes) {
      if (host.stdoutBytes === null) throw new Fault("Error", "binary standard output needs run({ stdoutBytes })");
      try {
        host.stdoutBytes(Uint8Array.from(bytes));
      } catch (e) {
        throw new Fault("Error", "cannot write standard output");
      }
    },
    streamOpen: (path) => fs.openRead(path),
    streamReadFile: (reader, limit) => fs.readChunk(reader, limit),
    streamClose: (reader) => fs.close(reader),
    readByte: () => (more() ? host.input.buf[host.input.pos++] : -1),
    atEnd: () => !more(),
  };
  std.io = io;
  //@end

  //@section process
  const PLATFORMS = { win32: "windows", darwin: "macos" };
  const process$ = {
    args: () => host.args.slice(), // a new array each call
    env: (name) => host.env[name] ?? "",
    hasEnv: (name) => host.env[name] !== undefined,
    cwd: () => host.cwd(),
    platform: () => PLATFORMS[host.platform] ?? host.platform,
  };
  std.process = process$;
  //@end

  //@section fs
  // std:fs on a Node.js-style fs module (run()'s options.fs), with the
  // checks and messages of stdlib/fs.go, so both targets fail alike.
  function nodeFs() {
    if (host.fs === null) throw new Fault("Error", "there is no file system here: run the module with Node.js, or pass run({ fs })");
    return host.fs;
  }
  const fsFail = (op, path, reason) => {
    throw new Fault("Error", `cannot ${op} ${path}: ${reason}`);
  };
  const REASONS = {
    ENOENT: "no such file or directory", EEXIST: "already exists", EISDIR: "is a directory",
    ENOTDIR: "not a directory", ENOTEMPTY: "directory not empty", EACCES: "permission denied", EPERM: "permission denied",
  };
  // attempt runs f, turning a host error into the Error for op on path.
  function attempt(op, path, f) {
    try {
      return f();
    } catch (e) {
      if (e instanceof Fault) throw e;
      return fsFail(op, path, REASONS[e.code] ?? e.message);
    }
  }
  // statOf returns path's stats, following symbolic links, or null if it
  // does not exist.
  const statOf = (op, path) => attempt(op, path, () => nodeFs().statSync(path, { throwIfNoEntry: false }) ?? null);
  function mustFile(op, path) {
    const st = statOf(op, path);
    if (st === null) fsFail(op, path, "no such file or directory");
    if (st.isDirectory()) fsFail(op, path, "is a directory");
    return st;
  }
  function mustDir(op, path) {
    const st = statOf(op, path);
    if (st === null) fsFail(op, path, "no such file or directory");
    if (!st.isDirectory()) fsFail(op, path, "not a directory");
  }
  function notDir(op, path) {
    const st = statOf(op, path);
    if (st !== null && st.isDirectory()) fsFail(op, path, "is a directory");
  }
  // byName sorts names in code point order, which is UTF-8 byte order, as
  // Go's os.ReadDir does.
  function byName(a, b) {
    const x = Array.from(a), y = Array.from(b);
    for (let i = 0; i < x.length && i < y.length; i++) {
      const c = x[i].codePointAt(0), d = y[i].codePointAt(0);
      if (c !== d) return c < d ? -1 : 1;
    }
    return x.length - y.length;
  }
  function entries(op, path) {
    return attempt(op, path, () => nodeFs().readdirSync(path, { withFileTypes: true })).sort((a, b) => byName(a.name, b.name));
  }
  function walk(root, rel, out) {
    const sep = isWindows() ? "\\" : "/";
    const dir = rel === "" ? root : root + sep + rel;
    for (const e of entries("walk", dir)) {
      const p = rel === "" ? e.name : rel + sep + e.name;
      out.push(p);
      if (e.isDirectory()) walk(root, p, out);
    }
    return out;
  }
  const fs = {
    openRead(path) {
      mustFile("open", path);
      const fd = attempt("open", path, () => nodeFs().openSync(path, "r"));
      const reader = { path, fd };
      host.fileReaders.add(reader);
      return reader;
    },
    readChunk(reader, limit) {
      if (reader.fd === null) fsFail("read", reader.path, "reader is closed");
      if (limit <= 0) throw new Fault("ArgumentError", "byte count must be positive");
      const data = new Uint8Array(Math.min(limit, 65536));
      const n = attempt("read", reader.path, () => nodeFs().readSync(reader.fd, data, 0, data.length, null));
      return Array.from(data.subarray(0, n));
    },
    close(reader) {
      if (reader.fd === null) return;
      const fd = reader.fd;
      reader.fd = null;
      host.fileReaders.delete(reader);
      attempt("close", reader.path, () => nodeFs().closeSync(fd));
    },
    readFile(path) {
      mustFile("read", path);
      return decodeUTF8(attempt("read", path, () => nodeFs().readFileSync(path)));
    },
    writeFile(path, data) {
      notDir("write", path);
      attempt("write", path, () => nodeFs().writeFileSync(path, data));
    },
    appendFile(path, data) {
      notDir("append to", path);
      attempt("append to", path, () => nodeFs().appendFileSync(path, data));
    },
    // Bytes cross as arrays of numbers (Array<uint8>).
    readBytes(path) {
      mustFile("read", path);
      return Array.from(attempt("read", path, () => nodeFs().readFileSync(path)));
    },
    writeBytes(path, bytes) {
      notDir("write", path);
      attempt("write", path, () => nodeFs().writeFileSync(path, Uint8Array.from(bytes)));
    },
    appendBytes(path, bytes) {
      notDir("append to", path);
      attempt("append to", path, () => nodeFs().appendFileSync(path, Uint8Array.from(bytes)));
    },
    exists: (path) => statOf("check", path) !== null,
    isFile(path) {
      const st = statOf("check", path);
      return st !== null && st.isFile();
    },
    isDir(path) {
      const st = statOf("check", path);
      return st !== null && st.isDirectory();
    },
    size: (path) => BigInt(mustFile("measure", path).size),
    copyFile(from, to) {
      mustFile("copy", from);
      notDir("copy to", to);
      attempt("copy to", to, () => nodeFs().copyFileSync(from, to));
    },
    rename(from, to) {
      attempt("rename", from, () => nodeFs().lstatSync(from));
      attempt("rename", from, () => nodeFs().renameSync(from, to));
    },
    remove(path) {
      const st = attempt("remove", path, () => nodeFs().lstatSync(path));
      if (st.isDirectory()) {
        if (attempt("remove", path, () => nodeFs().readdirSync(path)).length > 0) fsFail("remove", path, "directory not empty");
        attempt("remove", path, () => nodeFs().rmdirSync(path));
      } else {
        attempt("remove", path, () => nodeFs().unlinkSync(path));
      }
    },
    removeAll(path) {
      attempt("remove", path, () => nodeFs().rmSync(path, { recursive: true, force: true }));
    },
    mkdir(path) {
      if (statOf("create", path) !== null) fsFail("create", path, "already exists");
      attempt("create", path, () => nodeFs().mkdirSync(path));
    },
    mkdirAll(path) {
      const st = statOf("create", path);
      if (st !== null && !st.isDirectory()) fsFail("create", path, "already exists");
      attempt("create", path, () => nodeFs().mkdirSync(path, { recursive: true }));
    },
    readDir(path) {
      mustDir("list", path);
      return entries("list", path).map((e) => e.name);
    },
    walk(path) {
      mustDir("walk", path);
      return walk(path, "", []);
    },
    tempDir: () => host.tempDir(),
  };
  std.fs = fs;
  //@end

  //@section path
  // std:path: a line-by-line port of stdlib/path.go, which implements the
  // semantics of Node.js's path module (tested against it). Strings are
  // UTF-16 here and UTF-8 there; every character the rules look at is
  // ASCII, so the results are the same.
  const isDrive = (c) => (c >= "A" && c <= "Z") || (c >= "a" && c <= "z");
  const hasDrive = (p) => p.length >= 2 && isDrive(p[0]) && p[1] === ":";
  const asciiLower = (s) => s.replace(/[A-Z]+/g, (m) => m.toLowerCase());
  const equalFoldASCII = (a, b) => asciiLower(a) === asciiLower(b);

  function flavor(win) {
    const sep = win ? "\\" : "/";
    const isSep = (c) => c === "/" || (win && c === "\\");

    function normalizeString(p, allowAboveRoot) {
      let res = "", lastSegmentLength = 0, lastSlash = -1, dots = 0, c = "";
      for (let i = 0; i <= p.length; i++) {
        if (i < p.length) c = p[i];
        else if (isSep(c)) return res;
        else c = "/";
        if (isSep(c)) {
          if (lastSlash === i - 1 || dots === 1) {
            // an empty or "." segment
          } else if (dots === 2) {
            if (res.length < 2 || lastSegmentLength !== 2 || res[res.length - 1] !== "." || res[res.length - 2] !== ".") {
              if (res.length > 2) {
                const j = res.lastIndexOf(sep);
                if (j === -1) {
                  res = "";
                  lastSegmentLength = 0;
                } else {
                  res = res.slice(0, j);
                  lastSegmentLength = res.length - 1 - res.lastIndexOf(sep);
                }
                lastSlash = i;
                dots = 0;
                continue;
              } else if (res.length !== 0) {
                res = "";
                lastSegmentLength = 0;
                lastSlash = i;
                dots = 0;
                continue;
              }
            }
            if (allowAboveRoot) {
              res = res.length > 0 ? res + sep + ".." : "..";
              lastSegmentLength = 2;
            }
          } else {
            res = res.length > 0 ? res + sep + p.slice(lastSlash + 1, i) : p.slice(lastSlash + 1, i);
            lastSegmentLength = i - lastSlash - 1;
          }
          lastSlash = i;
          dots = 0;
        } else if (c === "." && dots !== -1) {
          dots++;
        } else {
          dots = -1;
        }
      }
      return res;
    }

    // uncRoot: [device, end] for a leading "\\server\share", or null.
    function uncRoot(p) {
      let j = 2;
      while (j < p.length && !isSep(p[j])) j++;
      if (j >= p.length || j === 2) return null;
      const server = p.slice(2, j);
      let last = j;
      while (j < p.length && isSep(p[j])) j++;
      if (j >= p.length || j === last) return null;
      last = j;
      while (j < p.length && !isSep(p[j])) j++;
      return ["\\\\" + server + "\\" + p.slice(last, j), j];
    }

    // winRoot: [device, rootEnd, absolute].
    function winRoot(p) {
      if (p.length === 0) return ["", 0, false];
      if (p.length === 1) return isSep(p[0]) ? ["", 1, true] : ["", 0, false];
      if (isSep(p[0])) {
        if (isSep(p[1])) {
          const u = uncRoot(p);
          if (u !== null) return [u[0], u[1], true];
        }
        return ["", 1, true];
      }
      if (hasDrive(p)) return p.length > 2 && isSep(p[2]) ? [p.slice(0, 2), 3, true] : [p.slice(0, 2), 2, false];
      return ["", 0, false];
    }

    function isAbsolute(p) {
      if (win) return p.length > 0 && (isSep(p[0]) || (p.length > 2 && hasDrive(p) && isSep(p[2])));
      return p.length > 0 && p[0] === "/";
    }

    function normalize(p) {
      if (p === "") return ".";
      if (!win) {
        const abs = p[0] === "/", trailing = p[p.length - 1] === "/";
        let p2 = normalizeString(p, !abs);
        if (p2 === "") return abs ? "/" : trailing ? "./" : ".";
        if (trailing) p2 += "/";
        return abs ? "/" + p2 : p2;
      }
      if (p.length === 1) return p === "/" ? "\\" : p;
      let device = "", hasDevice = false, rootEnd = 0, abs = false;
      if (isSep(p[0])) {
        abs = true;
        rootEnd = 1;
        if (isSep(p[1])) {
          const u = uncRoot(p);
          if (u !== null) {
            if (u[1] === p.length) return u[0] + "\\";
            device = u[0];
            hasDevice = true;
            rootEnd = u[1];
          }
        }
      } else if (hasDrive(p)) {
        device = p.slice(0, 2);
        hasDevice = true;
        rootEnd = 2;
        if (p.length > 2 && isSep(p[2])) {
          abs = true;
          rootEnd = 3;
        }
      }
      let tail = rootEnd < p.length ? normalizeString(p.slice(rootEnd), !abs) : "";
      if (tail === "" && !abs) tail = ".";
      if (tail !== "" && isSep(p[p.length - 1])) tail += "\\";
      if (!abs && !hasDevice && p.includes(":")) {
        if (hasDrive(tail)) return ".\\" + tail;
        for (let i = p.indexOf(":"); i !== -1; i = p.indexOf(":", i + 1)) {
          if (i === p.length - 1 || isSep(p[i + 1])) return ".\\" + tail;
        }
      }
      if (!hasDevice) return abs ? "\\" + tail : tail;
      return abs ? device + "\\" + tail : device + tail;
    }

    function join(parts) {
      let joined = "", first = "";
      for (const p of parts) {
        if (p === "") continue;
        if (joined === "") {
          joined = p;
          first = p;
        } else {
          joined += sep + p;
        }
      }
      if (joined === "") return ".";
      if (win) {
        let needsReplace = true, slashes = 0;
        if (isSep(first[0])) {
          slashes++;
          if (first.length > 1 && isSep(first[1])) {
            slashes++;
            if (first.length > 2) {
              if (isSep(first[2])) slashes++;
              else needsReplace = false;
            }
          }
        }
        if (needsReplace) {
          while (slashes < joined.length && isSep(joined[slashes])) slashes++;
          if (slashes >= 2) joined = "\\" + joined.slice(slashes);
        }
      }
      return normalize(joined);
    }

    function cwd() {
      let dir = host.cwd();
      if (!win && isWindows()) {
        dir = dir.replace(/\\/g, "/");
        const i = dir.indexOf("/");
        if (i >= 0) dir = dir.slice(i);
      }
      return dir;
    }

    function resolve(parts) {
      if (!win) {
        let resolved = "", abs = false;
        for (let i = parts.length - 1; i >= -1 && !abs; i--) {
          const p = i >= 0 ? parts[i] : cwd();
          if (p === "") continue;
          resolved = p + "/" + resolved;
          abs = p[0] === "/";
        }
        resolved = normalizeString(resolved, !abs);
        if (abs) return "/" + resolved;
        return resolved === "" ? "." : resolved;
      }
      let resolvedDevice = "", resolvedTail = "", resolvedAbs = false;
      for (let i = parts.length - 1; i >= -1; i--) {
        let p;
        if (i >= 0) {
          p = parts[i];
          if (p === "") continue;
        } else if (resolvedDevice === "") {
          p = cwd();
        } else {
          p = cwd();
          if (p.length > 2 && !equalFoldASCII(p.slice(0, 2), resolvedDevice) && p[2] === "\\") p = resolvedDevice + "\\";
        }
        const [device, rootEnd, abs] = winRoot(p);
        if (device !== "") {
          if (resolvedDevice !== "") {
            if (!equalFoldASCII(device, resolvedDevice)) continue;
          } else {
            resolvedDevice = device;
          }
        }
        if (resolvedAbs) {
          if (resolvedDevice !== "") break;
        } else {
          resolvedTail = p.slice(rootEnd) + "\\" + resolvedTail;
          resolvedAbs = abs;
          if (abs && resolvedDevice !== "") break;
        }
      }
      resolvedTail = normalizeString(resolvedTail, !resolvedAbs);
      if (resolvedAbs) return resolvedDevice + "\\" + resolvedTail;
      return resolvedDevice + resolvedTail || ".";
    }

    function relative(from, to) {
      if (from === to) return "";
      const fromOrig = resolve([from]), toOrig = resolve([to]);
      if (fromOrig === toOrig) return "";
      if (!win) {
        const fromStart = 1, fromEnd = fromOrig.length, fromLen = fromEnd - fromStart;
        const toStart = 1, toLen = toOrig.length - toStart;
        const length = Math.min(fromLen, toLen);
        let lastCommonSep = -1, i = 0;
        for (; i < length; i++) {
          const c = fromOrig[fromStart + i];
          if (c !== toOrig[toStart + i]) break;
          else if (c === "/") lastCommonSep = i;
        }
        if (i === length) {
          if (toLen > length) {
            if (toOrig[toStart + i] === "/") return toOrig.slice(toStart + i + 1);
            if (i === 0) return toOrig.slice(toStart + i);
          } else if (fromLen > length) {
            if (fromOrig[fromStart + i] === "/") lastCommonSep = i;
            else if (i === 0) lastCommonSep = 0;
          }
        }
        let out = "";
        for (i = fromStart + lastCommonSep + 1; i <= fromEnd; i++) {
          if (i === fromEnd || fromOrig[i] === "/") out += out === "" ? ".." : "/..";
        }
        return out + toOrig.slice(toStart + lastCommonSep);
      }
      const fromL = asciiLower(fromOrig), toL = asciiLower(toOrig);
      if (fromL === toL) return "";
      let fromStart = 0;
      while (fromStart < fromL.length && fromL[fromStart] === "\\") fromStart++;
      let fromEnd = fromL.length;
      while (fromEnd - 1 > fromStart && fromL[fromEnd - 1] === "\\") fromEnd--;
      const fromLen = fromEnd - fromStart;
      let toStart = 0;
      while (toStart < toL.length && toL[toStart] === "\\") toStart++;
      let toEnd = toL.length;
      while (toEnd - 1 > toStart && toL[toEnd - 1] === "\\") toEnd--;
      const toLen = toEnd - toStart;
      const length = Math.min(fromLen, toLen);
      let lastCommonSep = -1, i = 0;
      for (; i < length; i++) {
        const c = fromL[fromStart + i];
        if (c !== toL[toStart + i]) break;
        else if (c === "\\") lastCommonSep = i;
      }
      if (i !== length) {
        if (lastCommonSep === -1) return toOrig;
      } else {
        if (toLen > length) {
          if (toL[toStart + i] === "\\") return toOrig.slice(toStart + i + 1);
          if (i === 2) return toOrig.slice(toStart + i);
        }
        if (fromLen > length) {
          if (fromL[fromStart + i] === "\\") lastCommonSep = i;
          else if (i === 2) lastCommonSep = 3;
        }
        if (lastCommonSep === -1) lastCommonSep = 0;
      }
      let out = "";
      for (i = fromStart + lastCommonSep + 1; i <= fromEnd; i++) {
        if (i === fromEnd || fromL[i] === "\\") out += out === "" ? ".." : "\\..";
      }
      toStart += lastCommonSep;
      if (out !== "") return out + toOrig.slice(toStart, toEnd);
      if (toOrig[toStart] === "\\") toStart++;
      return toOrig.slice(toStart, toEnd);
    }

    function dirname(p) {
      if (p === "") return ".";
      if (!win) {
        const hasRoot = p[0] === "/";
        let end = -1, matchedSlash = true;
        for (let i = p.length - 1; i >= 1; i--) {
          if (p[i] === "/") {
            if (!matchedSlash) {
              end = i;
              break;
            }
          } else {
            matchedSlash = false;
          }
        }
        if (end === -1) return hasRoot ? "/" : ".";
        if (hasRoot && end === 1) return "//";
        return p.slice(0, end);
      }
      if (p.length === 1) return isSep(p[0]) ? p : ".";
      let rootEnd = -1, offset = 0;
      if (isSep(p[0])) {
        rootEnd = offset = 1;
        if (isSep(p[1])) {
          const u = uncRoot(p);
          if (u !== null) {
            if (u[1] === p.length) return p;
            rootEnd = offset = u[1] + 1;
          }
        }
      } else if (hasDrive(p)) {
        rootEnd = p.length > 2 && isSep(p[2]) ? 3 : 2;
        offset = rootEnd;
      }
      let end = -1, matchedSlash = true;
      for (let i = p.length - 1; i >= offset; i--) {
        if (isSep(p[i])) {
          if (!matchedSlash) {
            end = i;
            break;
          }
        } else {
          matchedSlash = false;
        }
      }
      if (end === -1) {
        if (rootEnd === -1) return ".";
        end = rootEnd;
      }
      return p.slice(0, end);
    }

    function basename(p, suffix) {
      let start = 0, end = -1, matchedSlash = true;
      if (win && hasDrive(p)) start = 2;
      if (suffix !== "" && suffix.length <= p.length) {
        if (suffix === p) return "";
        let extIdx = suffix.length - 1, firstNonSlashEnd = -1;
        for (let i = p.length - 1; i >= start; i--) {
          const c = p[i];
          if (isSep(c)) {
            if (!matchedSlash) {
              start = i + 1;
              break;
            }
            continue;
          }
          if (firstNonSlashEnd === -1) {
            matchedSlash = false;
            firstNonSlashEnd = i + 1;
          }
          if (extIdx >= 0) {
            if (c === suffix[extIdx]) {
              if (--extIdx === -1) end = i;
            } else {
              extIdx = -1;
              end = firstNonSlashEnd;
            }
          }
        }
        if (start === end) end = firstNonSlashEnd;
        else if (end === -1) end = p.length;
        return p.slice(start, end);
      }
      for (let i = p.length - 1; i >= start; i--) {
        if (isSep(p[i])) {
          if (!matchedSlash) {
            start = i + 1;
            break;
          }
        } else if (end === -1) {
          matchedSlash = false;
          end = i + 1;
        }
      }
      return end === -1 ? "" : p.slice(start, end);
    }

    function extname(p) {
      let start = 0, startDot = -1, startPart = 0, end = -1, matchedSlash = true, preDotState = 0;
      if (win && hasDrive(p)) start = startPart = 2;
      for (let i = p.length - 1; i >= start; i--) {
        const c = p[i];
        if (isSep(c)) {
          if (!matchedSlash) {
            startPart = i + 1;
            break;
          }
          continue;
        }
        if (end === -1) {
          matchedSlash = false;
          end = i + 1;
        }
        if (c === ".") {
          if (startDot === -1) startDot = i;
          else if (preDotState !== 1) preDotState = 1;
        } else if (startDot !== -1) {
          preDotState = -1;
        }
      }
      if (startDot === -1 || end === -1 || preDotState === 0 ||
          (preDotState === 1 && startDot === end - 1 && startDot === startPart + 1)) {
        return "";
      }
      return p.slice(startDot, end);
    }

    function root(p) {
      if (!win) return p.startsWith("/") ? "/" : "";
      if (p === "") return "";
      if (p.length === 1) return isSep(p[0]) ? p : "";
      if (isSep(p[0])) {
        let rootEnd = 1;
        if (isSep(p[1])) {
          const u = uncRoot(p);
          if (u !== null) rootEnd = u[1] < p.length ? u[1] + 1 : u[1];
        }
        return p.slice(0, rootEnd);
      }
      if (hasDrive(p)) return p.length > 2 && isSep(p[2]) ? p.slice(0, 3) : p.slice(0, 2);
      return "";
    }

    return {
      sep: () => sep,
      delimiter: () => (win ? ";" : ":"),
      join: (a, b) => join([a, b]),
      joinAll: (parts) => join(parts),
      resolve: (p) => resolve([p]),
      resolveAll: (parts) => resolve(parts),
      normalize, isAbsolute, relative, dirname, extname, root,
      basename: (p) => basename(p, ""),
      basenameSuffix: basename,
    };
  }

  const POSIX = flavor(false);
  const WIN32 = flavor(true);
  const path = {};
  for (const name of Object.keys(POSIX)) {
    const cap = name[0].toUpperCase() + name.slice(1);
    path[name] = (...args) => (isWindows() ? WIN32 : POSIX)[name](...args);
    path["posix" + cap] = POSIX[name];
    path["win32" + cap] = WIN32[name];
  }
  std.path = path;
  //@end

  //@section json
  // ---- std:json (OQ-JSON-01) ----
  //
  // A line-by-line twin of stdlib/json.go: the same parser, run over the
  // text's UTF-8 bytes, so both targets accept the same texts and fail with
  // the same messages and byte offsets. A json.Value is a frozen object
  // { k: kind, b, t: number text or string, e: elements or values, keys,
  // index: Map from key to position }.
  const JSON_MAX_DEPTH = 1000;
  const jNull = Object.freeze({ k: "null" });
  const jTrue = Object.freeze({ k: "bool", b: true });
  const jFalse = Object.freeze({ k: "bool", b: false });
  const jNumber = (t) => Object.freeze({ k: "number", t });
  const jString = (t) => Object.freeze({ k: "string", t });
  const jArray = (e) => Object.freeze({ k: "array", e });
  // jObject builds an object; a repeated key keeps its first position and
  // takes its last value.
  function jObject(keys, vals) {
    const o = { k: "object", e: [], keys: [], index: new Map() };
    for (let i = 0; i < keys.length; i++) {
      const at = o.index.get(keys[i]);
      if (at !== undefined) {
        o.e[at] = vals[i];
        continue;
      }
      o.index.set(keys[i], o.keys.length);
      o.keys.push(keys[i]);
      o.e.push(vals[i]);
    }
    return Object.freeze(o);
  }

  let jEncoder = null;
  let jDecoder = null;
  // hex4 is n (below 0x10000) in four hex digits; padStart is ES2017.
  const hex4 = (n) => ("000" + n.toString(16).toUpperCase()).slice(-4);
  // jRune decodes the character at b[i] (b is valid UTF-8).
  function jRune(b, i) {
    const c = b[i];
    if (c < 0x80) return c;
    if (c < 0xE0) return ((c & 0x1F) << 6) | (b[i + 1] & 0x3F);
    if (c < 0xF0) return ((c & 0x0F) << 12) | ((b[i + 1] & 0x3F) << 6) | (b[i + 2] & 0x3F);
    return ((c & 0x07) << 18) | ((b[i + 1] & 0x3F) << 12) | ((b[i + 2] & 0x3F) << 6) | (b[i + 3] & 0x3F);
  }
  const jDescribe = (r) => (r < 0x20 || (r >= 0x7F && r < 0xA0) ? "U+" + hex4(r) : "'" + String.fromCodePoint(r) + "'");
  const isHex = (c) => (c >= 0x30 && c <= 0x39) || (c >= 0x41 && c <= 0x46) || (c >= 0x61 && c <= 0x66);

  function jParse(text) {
    if (jEncoder === null) jEncoder = new TextEncoder();
    if (jDecoder === null) jDecoder = new TextDecoder("utf-8", { ignoreBOM: true });
    const s = jEncoder.encode(text), n = s.length;
    let i = 0, depth = 0;
    const fail = (at, reason) => {
      throw new Fault("Error", `${reason} at byte ${at}`);
    };
    const unexpected = () => {
      if (i >= n) fail(i, "unexpected end of input");
      fail(i, "unexpected character " + jDescribe(jRune(s, i)));
    };
    const space = () => {
      while (i < n && (s[i] === 0x20 || s[i] === 0x09 || s[i] === 0x0A || s[i] === 0x0D)) i++;
    };
    const word = (w) => {
      for (let j = 0; j < w.length; j++) {
        if (i >= n || s[i] !== w.charCodeAt(j)) unexpected();
        i++;
      }
    };
    const nest = () => {
      if (++depth > JSON_MAX_DEPTH) fail(i, `more than ${JSON_MAX_DEPTH} nested arrays and objects`);
    };
    const readHex4 = (at) => {
      if (i + 4 > n) fail(n, "unexpected end of input");
      let u = 0;
      for (let j = 0; j < 4; j++) {
        const c = s[i + j];
        if (!isHex(c)) fail(at, "invalid escape sequence");
        u = u * 16 + parseInt(String.fromCharCode(c), 16);
      }
      i += 4;
      return u;
    };
    const escape = () => {
      const at = i;
      i++;
      if (i >= n) fail(i, "unexpected end of input");
      const c = s[i];
      i++;
      switch (c) {
        case 0x22: return 0x22;
        case 0x5C: return 0x5C;
        case 0x2F: return 0x2F;
        case 0x62: return 0x08;
        case 0x66: return 0x0C;
        case 0x6E: return 0x0A;
        case 0x72: return 0x0D;
        case 0x74: return 0x09;
        case 0x75: {
          const u = readHex4(at);
          if (u < 0xD800 || u > 0xDFFF) return u;
          if (u < 0xDC00 && i + 1 < n && s[i] === 0x5C && s[i + 1] === 0x75) {
            const save = i;
            i += 2;
            const lo = readHex4(save);
            if (lo >= 0xDC00 && lo <= 0xDFFF) return 0x10000 + ((u - 0xD800) << 10) + (lo - 0xDC00);
            i = save;
          }
          return 0xFFFD;
        }
      }
      return fail(at, "invalid escape sequence");
    };
    const string = () => {
      i++;
      const parts = [];
      let run = i; // the start of the bytes not yet copied
      for (;;) {
        if (i >= n) fail(i, "unexpected end of input");
        const c = s[i];
        if (c === 0x22) {
          parts.push(jDecoder.decode(s.subarray(run, i)));
          i++;
          return parts.join("");
        } else if (c === 0x5C) {
          parts.push(jDecoder.decode(s.subarray(run, i)));
          parts.push(String.fromCodePoint(escape()));
          run = i;
        } else if (c < 0x20) {
          fail(i, `control character U+${hex4(c)} in a string`);
        } else {
          i++;
        }
      }
    };
    const number = () => {
      const start = i;
      const digits = () => {
        let k = 0;
        while (i < n && s[i] >= 0x30 && s[i] <= 0x39) {
          i++;
          k++;
        }
        return k;
      };
      if (s[i] === 0x2D) i++;
      if (i < n && s[i] === 0x30) i++;
      else if (digits() === 0) fail(start, "invalid number");
      if (i < n && s[i] === 0x2E) {
        i++;
        if (digits() === 0) fail(start, "invalid number");
      }
      if (i < n && (s[i] === 0x65 || s[i] === 0x45)) {
        i++;
        if (i < n && (s[i] === 0x2B || s[i] === 0x2D)) i++;
        if (digits() === 0) fail(start, "invalid number");
      }
      return jDecoder.decode(s.subarray(start, i));
    };
    const value = () => {
      space();
      if (i >= n) unexpected();
      const c = s[i];
      if (c === 0x7B) return object();
      if (c === 0x5B) return array();
      if (c === 0x22) return jString(string());
      if (c === 0x74) {
        word("true");
        return jTrue;
      }
      if (c === 0x66) {
        word("false");
        return jFalse;
      }
      if (c === 0x6E) {
        word("null");
        return jNull;
      }
      if (c === 0x2D || (c >= 0x30 && c <= 0x39)) return jNumber(number());
      return unexpected();
    };
    const array = () => {
      nest();
      i++;
      const e = [];
      space();
      if (i < n && s[i] === 0x5D) {
        i++;
        depth--;
        return jArray(e);
      }
      for (;;) {
        e.push(value());
        space();
        if (i < n && s[i] === 0x2C) {
          i++;
          continue;
        }
        if (i < n && s[i] === 0x5D) {
          i++;
          depth--;
          return jArray(e);
        }
        unexpected();
      }
    };
    const object = () => {
      nest();
      i++;
      const keys = [], vals = [];
      space();
      if (i < n && s[i] === 0x7D) {
        i++;
        depth--;
        return jObject(keys, vals);
      }
      for (;;) {
        space();
        if (i >= n || s[i] !== 0x22) unexpected();
        keys.push(string());
        space();
        if (i >= n || s[i] !== 0x3A) unexpected();
        i++;
        vals.push(value());
        space();
        if (i < n && s[i] === 0x2C) {
          i++;
          continue;
        }
        if (i < n && s[i] === 0x7D) {
          i++;
          depth--;
          return jObject(keys, vals);
        }
        unexpected();
      }
    };
    const v = value();
    space();
    if (i < n) unexpected();
    return v;
  }

  // jQuote writes s as a JSON string literal, escaping as JSON.stringify.
  function jQuote(s) {
    let out = "\"";
    for (const ch of s) {
      const r = ch.codePointAt(0);
      if (r === 0x22) out += "\\\"";
      else if (r === 0x5C) out += "\\\\";
      else if (r === 0x08) out += "\\b";
      else if (r === 0x0C) out += "\\f";
      else if (r === 0x0A) out += "\\n";
      else if (r === 0x0D) out += "\\r";
      else if (r === 0x09) out += "\\t";
      else if (r < 0x20) out += "\\u" + hex4(r).toLowerCase();
      else out += ch;
    }
    return out + "\"";
  }
  function jWrite(v, indent, prefix) {
    switch (v.k) {
      case "null": return "null";
      case "bool": return v.b ? "true" : "false";
      case "number": return v.t;
      case "string": return jQuote(v.t);
    }
    const obj = v.k === "object", inner = prefix + indent;
    let out = obj ? "{" : "[";
    for (let i = 0; i < v.e.length; i++) {
      if (i > 0) out += ",";
      if (indent !== "") out += "\n" + inner;
      if (obj) out += jQuote(v.keys[i]) + (indent !== "" ? ": " : ":");
      out += jWrite(v.e[i], indent, inner);
    }
    if (indent !== "" && v.e.length > 0) out += "\n" + prefix;
    return out + (obj ? "}" : "]");
  }

  const jArticle = (kind) =>
    kind === "null" ? "null" : kind === "array" || kind === "object" || kind === "array or object" ? "an " + kind : "a " + kind;
  function jWant(v, want) {
    if (v.k === want || (want === "array or object" && (v.k === "array" || v.k === "object"))) return;
    throw new Fault("TypeError", `expected ${jArticle(want)}, found ${jArticle(v.k)}`);
  }
  // jInt reads an integer number that fits in name's range lo to hi.
  function jInt(v, name, lo, hi) {
    jWant(v, "number");
    if (/[.eE]/.test(v.t)) throw new Fault("TypeError", `${v.t} is not an integer`);
    const x = BigInt(v.t);
    if (x < lo || x > hi) throw new Fault("RangeError", `${v.t} does not fit in '${name}'`);
    return x;
  }

  const json = {
    parse: (s) => jParse(s),
    stringify: (v) => jWrite(v, "", ""),
    stringifyIndent: (v, indent) => jWrite(v, indent, ""),
    kind: (v) => v.k,
    isNull: (v) => v.k === "null",
    asBool(v) {
      jWant(v, "bool");
      return v.b;
    },
    asString(v) {
      jWant(v, "string");
      return v.t;
    },
    asInt: (v) => Number(jInt(v, "int", -2147483648n, 2147483647n)),
    asInt64: (v) => jInt(v, "int64", -9223372036854775808n, 9223372036854775807n),
    asFloat(v) {
      jWant(v, "number");
      const f = Number(v.t);
      if (!Number.isFinite(f)) throw new Fault("RangeError", `${v.t} is out of range for float64`);
      return f;
    },
    length(v) {
      jWant(v, "array or object");
      return v.e.length;
    },
    at(v, i) {
      jWant(v, "array");
      if (!(i >= 0 && i < v.e.length)) throw new Fault("RangeError", `index ${i} is out of range for an array of length ${v.e.length}`);
      return v.e[Number(i)];
    },
    items(v) {
      jWant(v, "array");
      return v.e.slice();
    },
    has(v, key) {
      jWant(v, "object");
      return v.index.has(key);
    },
    get(v, key) {
      jWant(v, "object");
      const at = v.index.get(key);
      if (at === undefined) throw new Fault("Error", "no key " + jQuote(key));
      return v.e[at];
    },
    keys(v) {
      jWant(v, "object");
      return v.keys.slice();
    },
    nullValue: () => jNull,
    fromBool: (b) => (b ? jTrue : jFalse),
    fromString: (s) => jString(s),
    fromInt: (n) => jNumber(String(n)),
    fromInt64: (n) => jNumber(String(n)),
    fromFloat(f) {
      if (!Number.isFinite(f)) throw new Fault("ArgumentError", `${String(f)} cannot be written in JSON`);
      return jNumber(String(f));
    },
    fromArray: (a) => jArray(a.slice()),
    fromObject(keys, vals) {
      if (keys.length !== vals.length) throw new Fault("ArgumentError", `${keys.length} ${keys.length === 1 ? "key" : "keys"} but ${vals.length} ${vals.length === 1 ? "value" : "values"}`);
      return jObject(keys, vals);
    },
  };
  std.json = json;
  //@end

  //@section time
  const clockEpoch = BigInt(Math.trunc(performance.timeOrigin * 1000)) * 1000n;
  const clockNanos = () => clockEpoch + BigInt(Math.trunc(performance.now() * 1e6));
  const clockSeconds = () => Number(clockNanos()) / 1e9;
  std.time = {
    now: clockSeconds,
    nowNanoSec: clockNanos,
    nowMilliSec: () => clockNanos() / 1000000n,
    last: start => clockSeconds() - start,
    sleep: ms => {
      if (ms > 0) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
    },
  };
  //@end

  //@section csv
  // ---- std:csv (OQ-CSV-01) ----
  //
  // A line-by-line twin of stdlib/csv.go, run over the text's UTF-8 bytes
  // so that error columns (in bytes) agree.
  let cEncoder = null;
  let cDecoder = null;
  function csvSep(c) {
    if (c === 0x22) throw new Fault("ArgumentError", "the separator cannot be '\"'");
    if (c === 0x0D) throw new Fault("ArgumentError", "the separator cannot be '\\r'");
    if (c === 0x0A) throw new Fault("ArgumentError", "the separator cannot be '\\n'");
    return String.fromCodePoint(c);
  }
  function csvParse(text, sepText) {
    if (cEncoder === null) cEncoder = new TextEncoder();
    if (cDecoder === null) cDecoder = new TextDecoder("utf-8", { ignoreBOM: true });
    const s = cEncoder.encode(text), sep = cEncoder.encode(sepText), n = s.length;
    const records = [];
    let i = 0;
    if (n >= 3 && s[0] === 0xEF && s[1] === 0xBB && s[2] === 0xBF) i = 3;
    let line = 1, lineStart = i;
    const fail = (l, at, msg) => {
      throw new Fault("Error", `line ${l}, column ${at - lineStart + 1}: ${msg}`);
    };
    // lineBreak is the length of the line break at j: 1 for "\n", 2 for
    // "\r\n", 0 for none.
    const lineBreak = (j) => (j < n && s[j] === 0x0A ? 1 : j + 1 < n && s[j] === 0x0D && s[j + 1] === 0x0A ? 2 : 0);
    const atSep = (j) => {
      if (j + sep.length > n) return false;
      for (let k = 0; k < sep.length; k++) if (s[j + k] !== sep[k]) return false;
      return true;
    };
    const text8 = (a, b) => cDecoder.decode(s.subarray(a, b));
    while (i < n) {
      const k = lineBreak(i);
      if (k > 0) { // an empty line
        i += k;
        line++;
        lineStart = i;
        continue;
      }
      const record = [];
      for (;;) {
        let field = "";
        if (i < n && s[i] === 0x22) {
          const qline = line, qstart = lineStart, qat = i;
          i++;
          let from = i;
          for (;;) {
            if (i >= n) {
              lineStart = qstart;
              fail(qline, qat, "quoted field has no closing '\"'");
            }
            const c = s[i];
            if (c === 0x22) {
              if (i + 1 < n && s[i + 1] === 0x22) {
                field += text8(from, i + 1);
                i += 2;
                from = i;
                continue;
              }
              field += text8(from, i);
              i++;
              break;
            }
            i++;
            if (c === 0x0A) {
              line++;
              lineStart = i;
            }
          }
          if (i < n && !atSep(i) && lineBreak(i) === 0) {
            fail(line, i, "expected a separator or a line break after the closing '\"'");
          }
        } else {
          const from = i;
          while (i < n && !atSep(i) && lineBreak(i) === 0) {
            if (s[i] === 0x22) fail(line, i, "'\"' in an unquoted field; quote the field and write the '\"' twice");
            i++;
          }
          field = text8(from, i);
        }
        record.push(field);
        if (i < n && atSep(i)) {
          i += sep.length;
          continue;
        }
        break;
      }
      records.push(record);
      const k2 = lineBreak(i);
      if (k2 > 0) {
        i += k2;
        line++;
        lineStart = i;
      }
    }
    return records;
  }
  function csvFormat(records, sep) {
    let out = "";
    for (let r = 0; r < records.length; r++) {
      const record = records[r];
      if (record.length === 0) throw new Fault("ArgumentError", `rows[${r}] has no fields; a CSV record has at least one`);
      for (let i = 0; i < record.length; i++) {
        const field = record[i];
        if (i > 0) out += sep;
        if (field.includes(sep) || /["\r\n]/.test(field) || (record.length === 1 && field === "")) {
          out += '"' + field.replace(/"/g, '""') + '"';
        } else {
          out += field;
        }
      }
      out += "\n";
    }
    return out;
  }
  std.csv = {
    parse: (text) => csvParse(text, ","),
    parseWith: (text, sep) => csvParse(text, csvSep(sep)),
    format: (rows) => csvFormat(rows, ","),
    formatWith: (rows, sep) => csvFormat(rows, csvSep(sep)),
  };
  //@end

  //@section matrix
  // ---- std:matrix (OQ-TYPE-03a) ----
  //
  // A line-by-line twin of stdlib/matrix.go: the same IEEE 754 operations
  // in the same order, so both targets give bit-identical results.
  function mFault(msg) {
    throw new Fault("ArgumentError", msg);
  }
  function mSize(n, what) {
    if (n < 0) mFault(`${what} cannot be negative (${n})`);
    return n;
  }
  const mCount = (n, noun) => (n === 1 ? "1 " + noun : `${n} ${noun}s`);
  function mShape(m) {
    if (m.length === 0) return [0, 0];
    const cols = m[0].length;
    for (let i = 0; i < m.length; i++) {
      if (m[i].length !== cols) mFault(`the matrix is not rectangular: row ${i} has ${mCount(m[i].length, "column")}, row 0 has ${cols}`);
    }
    return [m.length, cols];
  }
  function mSquare(m) {
    const [r, c] = mShape(m);
    if (r !== c) mFault(`the matrix must be square, not ${r}x${c}`);
    return r;
  }
  function mZeros(rows, cols) {
    const out = [];
    for (let i = 0; i < rows; i++) {
      const row = [];
      for (let j = 0; j < cols; j++) row.push(0);
      out.push(row);
    }
    return out;
  }
  function mIdentity(n) {
    const out = mZeros(n, n);
    for (let i = 0; i < n; i++) out[i][i] = 1;
    return out;
  }
  const mCopy = (m) => m.map((row) => row.slice());
  function mAddSub(a, b, sub, f32) {
    const [ar, ac] = mShape(a), [br, bc] = mShape(b);
    if (ar !== br || ac !== bc) mFault(`cannot ${sub ? "subtract" : "add"} a ${ar}x${ac} matrix and a ${br}x${bc} matrix`);
    const out = mZeros(ar, ac);
    for (let i = 0; i < ar; i++) {
      for (let j = 0; j < ac; j++) {
        const value = sub ? a[i][j] - b[i][j] : a[i][j] + b[i][j];
        out[i][j] = f32 ? Math.fround(value) : value;
      }
    }
    return out;
  }
  function mScale(m, k, f32) {
    const [r, c] = mShape(m);
    const out = mZeros(r, c);
    for (let i = 0; i < r; i++) {
      for (let j = 0; j < c; j++) {
        const value = m[i][j] * k;
        out[i][j] = f32 ? Math.fround(value) : value;
      }
    }
    return out;
  }
  function mMul(a, b, f32) {
    const [ar, ac] = mShape(a), [br, bc] = mShape(b);
    if (ac !== br) mFault(`cannot multiply a ${ar}x${ac} matrix by a ${br}x${bc} matrix: the first has ${mCount(ac, "column")}, the second ${mCount(br, "row")}`);
    const out = mZeros(ar, bc);
    if (bc === 0) return out;
    const block = 32;
    for (let base = 0; base < ac; base += block) {
      const end = Math.min(base + block, ac);
      for (let i = 0; i < ar; i++) {
        const row = out[i], left = a[i];
        for (let k = base; k < end; k++) {
          const x = left[k], right = b[k];
          if (f32) {
            for (let j = 0; j < bc; j++) row[j] = Math.fround(row[j] + Math.fround(x * right[j]));
          } else {
            for (let j = 0; j < bc; j++) row[j] += x * right[j];
          }
        }
      }
    }
    return out;
  }
  function mMulVec(m, v, f32) {
    const [r, c] = mShape(m);
    if (v.length !== c) mFault(`cannot multiply a ${r}x${c} matrix by a vector of length ${v.length}`);
    const out = [];
    for (let i = 0; i < r; i++) {
      let s = 0;
      if (f32) {
        for (let k = 0; k < c; k++) s = Math.fround(s + Math.fround(m[i][k] * v[k]));
      } else {
        for (let k = 0; k < c; k++) s += m[i][k] * v[k];
      }
      out.push(s);
    }
    return out;
  }
  function mTranspose(m) {
    const [r, c] = mShape(m);
    const out = mZeros(c, r);
    for (let i = 0; i < r; i++) {
      for (let j = 0; j < c; j++) out[j][i] = m[i][j];
    }
    return out;
  }
  function mPivot(a, k) {
    let p = k;
    for (let i = k + 1; i < a.length; i++) {
      if (Math.abs(a[i][k]) > Math.abs(a[p][k])) p = i;
    }
    return p;
  }
  function mSwap(a, i, j) {
    const t = a[i];
    a[i] = a[j];
    a[j] = t;
  }
  function mDet(m) {
    const n = mSquare(m), a = mCopy(m);
    let det = 1, exponent = 0;
    for (let k = 0; k < n; k++) {
      const p = mPivot(a, k);
      if (a[p][k] === 0) return 0;
      if (p !== k) {
        mSwap(a, p, k);
        det = -det;
      }
      const [fraction, e] = frexp(a[k][k]);
      let adjustment;
      [det, adjustment] = frexp(det * fraction);
      exponent += e + adjustment;
      for (let i = k + 1; i < n; i++) {
        const f = a[i][k] / a[k][k];
        for (let j = k + 1; j < n; j++) a[i][j] -= f * a[k][j];
      }
    }
    return ldexp(det, exponent);
  }
  const mSingular = () => {
    throw new Fault("Error", "the matrix is singular");
  };
  function mInverse(m) {
    const n = mSquare(m), a = mCopy(m), inv = mIdentity(n);
    for (let k = 0; k < n; k++) {
      const p = mPivot(a, k);
      if (a[p][k] === 0) mSingular();
      mSwap(a, p, k);
      mSwap(inv, p, k);
      const piv = a[k][k];
      for (let j = 0; j < n; j++) {
        a[k][j] /= piv;
        inv[k][j] /= piv;
      }
      for (let i = 0; i < n; i++) {
        if (i === k) continue;
        const f = a[i][k];
        for (let j = 0; j < n; j++) {
          a[i][j] -= f * a[k][j];
          inv[i][j] -= f * inv[k][j];
        }
      }
    }
    return inv;
  }
  function mSolve(m, b) {
    const n = mSquare(m);
    if (b.length !== n) mFault(`cannot solve a ${n}x${n} system with a right-hand side of length ${b.length}`);
    const a = mCopy(m), y = b.slice();
    for (let k = 0; k < n; k++) {
      const p = mPivot(a, k);
      if (a[p][k] === 0) mSingular();
      mSwap(a, p, k);
      mSwap(y, p, k);
      for (let i = k + 1; i < n; i++) {
        const f = a[i][k] / a[k][k];
        for (let j = k + 1; j < n; j++) a[i][j] -= f * a[k][j];
        y[i] -= f * y[k];
      }
    }
    const x = new Array(n).fill(0);
    for (let i = n - 1; i >= 0; i--) {
      let s = y[i];
      for (let j = i + 1; j < n; j++) s -= a[i][j] * x[j];
      x[i] = s / a[i][i];
    }
    return x;
  }
  function mFormat(m) {
    mShape(m);
    return m.map((row) => "[" + row.map((x) => String(x)).join(", ") + "]").join("\n");
  }
  std.matrix = {
    zeros: (r, c) => mZeros(mSize(r, "the number of rows"), mSize(c, "the number of columns")),
    identity: (n) => mIdentity(mSize(n, "the size")),
    rows: (m) => mShape(m)[0],
    cols: (m) => mShape(m)[1],
    add: (a, b) => mAddSub(a, b, false),
    sub: (a, b) => mAddSub(a, b, true),
    scale: mScale,
    mul: mMul,
    mulVec: mMulVec,
    transpose: mTranspose,
    det: mDet,
    inverse: mInverse,
    solve: mSolve,
    format: mFormat,
    zeros32: (r, c) => mZeros(mSize(r, "the number of rows"), mSize(c, "the number of columns")),
    identity32: (n) => mIdentity(mSize(n, "the size")),
    rows32: (m) => mShape(m)[0],
    cols32: (m) => mShape(m)[1],
    add32: (a, b) => mAddSub(a, b, false, true),
    sub32: (a, b) => mAddSub(a, b, true, true),
    scale32: (m, k) => mScale(m, k, true),
    mul32: (a, b) => mMul(a, b, true),
    mulVec32: (m, v) => mMulVec(m, v, true),
    transpose32: mTranspose,
  };
  //@end

  //@section simd
  function simdCheck(v, lanes) {
    if (v.length !== lanes && v.length !== 2 * lanes)
      throw new Fault("ArgumentError", `expected ${lanes} or ${2 * lanes} lanes, found ${v.length}`);
  }
  function simdPair(a, b, lanes) {
    simdCheck(a, lanes);
    simdCheck(b, lanes);
    if (a.length !== b.length)
      throw new Fault("ArgumentError", `vector lengths differ (${a.length} and ${b.length})`);
  }
  const simdRound = (value, lanes) => lanes === 4 ? Math.fround(value) : value;
  const simdBinary = (lanes, op) => (a, b) => {
    simdPair(a, b, lanes);
    return a.map((value, i) => simdRound(op(value, b[i]), lanes));
  };
  const simdCompare = (lanes, op) => (a, b) => {
    simdPair(a, b, lanes);
    let mask = 0;
    for (let i = 0; i < a.length; i++) if (op(a[i], b[i])) mask |= 1 << i;
    return mask;
  };
  const simdDot = (lanes) => (a, b) => {
    simdPair(a, b, lanes);
    let sum = 0;
    for (let i = 0; i < a.length; i++) sum = simdRound(sum + simdRound(a[i] * b[i], lanes), lanes);
    return sum;
  };
  const simdSum = (lanes) => (a) => {
    simdCheck(a, lanes);
    let sum = 0;
    for (const value of a) sum = simdRound(sum + value, lanes);
    return sum;
  };
  const simdExtrema = (lanes, op) => (a) => {
    simdCheck(a, lanes);
    return op(...a);
  };
  const simdShuffle = (lanes) => (a, order) => {
    simdCheck(a, lanes);
    if (a.length !== order.length)
      throw new Fault("ArgumentError", `shuffle requires ${a.length} indices, found ${order.length}`);
    return Array.from(order, (index) => {
      if (index >= a.length) throw new Fault("RangeError", `shuffle index ${index} is outside ${a.length} lanes`);
      return a[index];
    });
  };
  function simdExpApprox(x) {
    if (!(x >= -80 && x <= 80)) return Math.exp(x);
    const k = Math.floor(x / Math.LN2 + 0.5);
    const r = x - k * Math.LN2;
    let term = 1, sum = 1;
    for (let n = 1; n <= 7; n++) {
      term *= r / n;
      sum += term;
    }
    return sum * Math.pow(2, k);
  }
  const simdExp = (lanes, op) => (a) => {
    simdCheck(a, lanes);
    return a.map((x) => simdRound(op(x), lanes));
  };
  std.simd = {
    add32: simdBinary(4, (a, b) => a + b),
    add64: simdBinary(2, (a, b) => a + b),
    sub32: simdBinary(4, (a, b) => a - b),
    sub64: simdBinary(2, (a, b) => a - b),
    mul32: simdBinary(4, (a, b) => a * b),
    mul64: simdBinary(2, (a, b) => a * b),
    div32: simdBinary(4, (a, b) => a / b),
    div64: simdBinary(2, (a, b) => a / b),
    eq32: simdCompare(4, (a, b) => a === b),
    eq64: simdCompare(2, (a, b) => a === b),
    lt32: simdCompare(4, (a, b) => a < b),
    lt64: simdCompare(2, (a, b) => a < b),
    dot32: simdDot(4),
    dot64: simdDot(2),
    sum32: simdSum(4),
    sum64: simdSum(2),
    min32: simdExtrema(4, Math.min),
    min64: simdExtrema(2, Math.min),
    max32: simdExtrema(4, Math.max),
    max64: simdExtrema(2, Math.max),
    shuffle32: simdShuffle(4),
    shuffle64: simdShuffle(2),
    exp32: simdExp(4, Math.exp),
    exp64: simdExp(2, Math.exp),
    expApprox32: simdExp(4, simdExpApprox),
    expApprox64: simdExp(2, simdExpApprox),
  };
  //@end

  /*@URL_MODULE@*/
  //@section semver
  // ---- std:semver (OQ-MOD-01) ----
  //
  // A line-by-line twin of stdlib/semver.go: SemVer 2.0.0 versions, with
  // node-semver's precedence and ranges. Numbers stay digit strings.
  const svDigits = (s) => /^[0-9]+$/.test(s);
  const svNumber = (s) => svDigits(s) && (s === "0" || s[0] !== "0");
  const svIdentChars = (s) => /^[0-9A-Za-z-]+$/.test(s);
  function svIdents(s, pre) {
    const ids = s.split(".");
    for (const id of ids) {
      if (!svIdentChars(id) || (pre && svDigits(id) && !svNumber(id))) return null;
    }
    return ids;
  }
  // svTail parses the -PRERELEASE+BUILD after a version's numbers into v.
  function svTail(s, v) {
    const plus = s.indexOf("+");
    if (plus >= 0) {
      const ids = svIdents(s.slice(plus + 1), false);
      if (ids === null) return false;
      v.build = ids;
      s = s.slice(0, plus);
    }
    if (s === "") return true;
    if (s[0] !== "-") return false;
    const ids = svIdents(s.slice(1), true);
    if (ids === null) return false;
    v.pre = ids;
    return true;
  }
  function svParse(s) {
    let end = s.search(/[-+]/);
    if (end < 0) end = s.length;
    const nums = s.slice(0, end).split(".");
    if (nums.length !== 3 || !svNumber(nums[0]) || !svNumber(nums[1]) || !svNumber(nums[2])) return null;
    const v = { major: nums[0], minor: nums[1], patch: nums[2], pre: [], build: [] };
    return svTail(s.slice(end), v) ? v : null;
  }
  const svQuote = (s) => '"' + s + '"';
  function svMust(s) {
    const v = svParse(s);
    if (v === null) throw new Fault("ArgumentError", `${svQuote(s)} is not a valid version: SemVer 2.0.0 is MAJOR.MINOR.PATCH, e.g. 1.2.3 or 1.2.3-rc.1`);
    return v;
  }
  function svInt(digits, what) {
    if (digits.length > 10 || (digits.length === 10 && digits > "2147483647")) {
      throw new Fault("RangeError", `the ${what} version ${digits} does not fit in 'int'`);
    }
    return Number(digits);
  }
  const svSign = (n) => (n < 0 ? -1 : n > 0 ? 1 : 0);
  const svCompareNum = (a, b) => (a.length !== b.length ? svSign(a.length - b.length) : a < b ? -1 : a > b ? 1 : 0);
  function svCompareIdent(a, b) {
    const an = svDigits(a), bn = svDigits(b);
    if (an && bn) return svCompareNum(a, b);
    if (an) return -1;
    if (bn) return 1;
    return a < b ? -1 : a > b ? 1 : 0;
  }
  function svCompare(a, b) {
    for (const c of [svCompareNum(a.major, b.major), svCompareNum(a.minor, b.minor), svCompareNum(a.patch, b.patch)]) {
      if (c !== 0) return c;
    }
    if (a.pre.length === 0 && b.pre.length === 0) return 0;
    if (a.pre.length === 0) return 1;
    if (b.pre.length === 0) return -1;
    for (let i = 0; i < a.pre.length && i < b.pre.length; i++) {
      const c = svCompareIdent(a.pre[i], b.pre[i]);
      if (c !== 0) return c;
    }
    return svSign(a.pre.length - b.pre.length);
  }
  // svInc adds one to a number written in digits.
  function svInc(d) {
    const b = d.split("");
    for (let i = b.length - 1; i >= 0; i--) {
      if (b[i] < "9") {
        b[i] = String.fromCharCode(b[i].charCodeAt(0) + 1);
        return b.join("");
      }
      b[i] = "0";
    }
    return "1" + b.join("");
  }
  // svParsePartial parses an x-range: nums holds "" for a missing or x part.
  function svParsePartial(s) {
    const p = { nums: ["", "", ""], pre: [] };
    let end = s.search(/[-+]/);
    if (end < 0) end = s.length;
    const parts = s.slice(0, end).split(".");
    if (parts.length > 3) return null;
    let wild = false;
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (part === "x" || part === "X" || part === "*") {
        wild = true;
      } else if (svNumber(part)) {
        if (!wild) p.nums[i] = part;
      } else {
        return null;
      }
    }
    if (end < s.length) {
      if (parts.length !== 3) return null;
      const v = { pre: [], build: [] };
      if (!svTail(s.slice(end), v)) return null;
      if (!wild) p.pre = v.pre;
    }
    return p;
  }
  const svFull = (major, minor, patch, pre) => ({ major, minor, patch, pre, build: [] });
  const svZeroPre = ["0"];
  const svNone = { op: "<", v: svFull("0", "0", "0", svZeroPre) };
  function svDesugar(op, p) {
    let [M, m, pt] = p.nums;
    const xM = M === "", xm = xM || m === "", xp = xm || pt === "";
    const ge = (v) => ({ op: ">=", v }), lt = (v) => ({ op: "<", v });
    if (op === "~" || op === "~>") {
      if (xM) return [];
      if (xm) return [ge(svFull(M, "0", "0", [])), lt(svFull(svInc(M), "0", "0", svZeroPre))];
      if (xp) return [ge(svFull(M, m, "0", [])), lt(svFull(M, svInc(m), "0", svZeroPre))];
      return [ge(svFull(M, m, pt, p.pre)), lt(svFull(M, svInc(m), "0", svZeroPre))];
    }
    if (op === "^") {
      if (xM) return [];
      if (xm) return [ge(svFull(M, "0", "0", [])), lt(svFull(svInc(M), "0", "0", svZeroPre))];
      if (xp) {
        if (M === "0") return [ge(svFull(M, m, "0", [])), lt(svFull(M, svInc(m), "0", svZeroPre))];
        return [ge(svFull(M, m, "0", [])), lt(svFull(svInc(M), "0", "0", svZeroPre))];
      }
      const low = ge(svFull(M, m, pt, p.pre));
      if (M === "0" && m === "0") return [low, lt(svFull(M, m, svInc(pt), svZeroPre))];
      if (M === "0") return [low, lt(svFull(M, svInc(m), "0", svZeroPre))];
      return [low, lt(svFull(svInc(M), "0", "0", svZeroPre))];
    }
    if (!xp) return [{ op: op === "" ? "=" : op, v: svFull(M, m, pt, p.pre) }];
    if (op === "=") op = "";
    if (xM) return op === ">" || op === "<" ? [svNone] : [];
    if (op !== "") {
      if (xm) m = "0";
      pt = "0";
      if (op === ">") {
        op = ">=";
        if (xm) {
          M = svInc(M);
          m = "0";
        } else {
          m = svInc(m);
        }
      } else if (op === "<=") {
        op = "<";
        if (xm) M = svInc(M);
        else m = svInc(m);
      }
      return [{ op, v: svFull(M, m, pt, op === "<" ? svZeroPre : []) }];
    }
    if (xm) return [ge(svFull(M, "0", "0", [])), lt(svFull(svInc(M), "0", "0", svZeroPre))];
    return [ge(svFull(M, m, "0", [])), lt(svFull(M, svInc(m), "0", svZeroPre))];
  }
  function svHyphen(from, to) {
    const out = [];
    const [fM, fm, fp] = from.nums, [tM, tm, tp] = to.nums;
    if (fM === "") {
      // no lower bound
    } else if (fm === "") {
      out.push({ op: ">=", v: svFull(fM, "0", "0", []) });
    } else if (fp === "") {
      out.push({ op: ">=", v: svFull(fM, fm, "0", []) });
    } else {
      out.push({ op: ">=", v: svFull(fM, fm, fp, from.pre) });
    }
    if (tM === "") {
      // no upper bound
    } else if (tm === "") {
      out.push({ op: "<", v: svFull(svInc(tM), "0", "0", svZeroPre) });
    } else if (tp === "") {
      out.push({ op: "<", v: svFull(tM, svInc(tm), "0", svZeroPre) });
    } else {
      out.push({ op: "<=", v: svFull(tM, tm, tp, to.pre) });
    }
    return out;
  }
  // svAppend adds cs to set, leaving out >=0.0.0 (node-semver's replaceGTE0).
  function svAppend(set, cs) {
    for (const c of cs) {
      if (c.op === ">=" && c.v.major === "0" && c.v.minor === "0" && c.v.patch === "0" && c.v.pre.length === 0) continue;
      set.push(c);
    }
    return set;
  }
  const svOps = ["~>", "~", "^", "<=", ">=", "<", ">", "="];
  // svParseRange returns { sets } or { error }.
  function svParseRange(r) {
    const bad = (why) => ({ error: `${svQuote(r)} is not a valid range: ${why}` });
    let sets = [];
    for (const part of r.split("||")) {
      const words = part.split(/[ \t]+/).filter((w) => w !== "");
      if (words.length === 3 && words[1] === "-") {
        const from = svParsePartial(words[0]), to = svParsePartial(words[2]);
        if (from === null || to === null) return bad(`${words[0]} - ${words[2]} is not a hyphen range of versions`);
        sets.push(svAppend([], svHyphen(from, to)));
        continue;
      }
      const set = [];
      for (let i = 0; i < words.length; i++) {
        let w = words[i];
        let op = "";
        for (const o of svOps) {
          if (w.startsWith(o)) {
            op = o;
            break;
          }
        }
        if (op === w && i + 1 < words.length) {
          i++;
          w += words[i];
        }
        const p = svParsePartial(w.slice(op.length));
        if (p === null) return bad(`${svQuote(w)} is not a comparator`);
        svAppend(set, svDesugar(op, p));
      }
      sets.push(set);
    }
    if (sets.length > 1) {
      for (const set of sets) {
        if (set.length === 0) return { sets: [set] };
      }
    }
    return { sets };
  }
  function svTest(c, v) {
    const d = svCompare(v, c.v);
    switch (c.op) {
      case "": return true;
      case "=": return d === 0;
      case "<": return d < 0;
      case "<=": return d <= 0;
      case ">": return d > 0;
    }
    return d >= 0;
  }
  function svTestSet(set, v) {
    for (const c of set) if (!svTest(c, v)) return false;
    if (v.pre.length === 0) return true;
    for (const c of set) {
      if (c.op !== "" && c.v.pre.length > 0 && c.v.major === v.major && c.v.minor === v.minor && c.v.patch === v.patch) return true;
    }
    return false;
  }
  const svCmp = (a, b) => svCompare(svMust(a), svMust(b));
  std.semver = {
    valid: (s) => svParse(s) !== null,
    validRange: (r) => svParseRange(r).error === undefined,
    compare: svCmp,
    eq: (a, b) => svCmp(a, b) === 0,
    neq: (a, b) => svCmp(a, b) !== 0,
    gt: (a, b) => svCmp(a, b) > 0,
    gte: (a, b) => svCmp(a, b) >= 0,
    lt: (a, b) => svCmp(a, b) < 0,
    lte: (a, b) => svCmp(a, b) <= 0,
    satisfies(s, r) {
      const v = svMust(s);
      const range = svParseRange(r);
      if (range.error !== undefined) throw new Fault("ArgumentError", range.error);
      return range.sets.some((set) => svTestSet(set, v));
    },
    major: (s) => svInt(svMust(s).major, "major"),
    minor: (s) => svInt(svMust(s).minor, "minor"),
    patch: (s) => svInt(svMust(s).patch, "patch"),
    prerelease: (s) => svMust(s).pre.join("."),
    build: (s) => svMust(s).build.join("."),
  };
  //@end

  // lineWriter collects text and passes each complete line to emit;
  // flush passes on the rest.
  function lineWriter(emit) {
    let pending = "";
    const write = (text) => {
      const lines = (pending + text).split("\n");
      pending = lines.pop();
      for (const line of lines) emit(line);
    };
    write.flush = () => {
      if (pending !== "") emit(pending);
      pending = "";
    };
    return write;
  }

  // run calls the entry point, and returns main's int result. Its options
  // are the program's environment, all optional:
  //   stdout(text), stderr(text)  where trace and io.print, and io.error
  //       and io.warn, write; by default whole lines go to options.trace
  //       (or console.log) and console.error
  //   trace(line)  receives each line of standard output, when stdout is
  //       not given
  //   stdoutBytes(bytes)  receives raw Uint8Array output from io.stream.write
  //   stdin()      returns the next chunk of standard input as a
  //       Uint8Array, or null at its end (default: no input)
  //   args, env    command-line arguments (an array of strings) and
  //       environment variables (an object)
  //   cwd(), platform  the working directory and Node.js's
  //       process.platform name (default "/" and "browser")
  //   color        whether io.error and io.warn color their lines
  //   fs, tempDir()  a Node.js-style fs module for std:fs, and the
  //       temporary directory
  // Running the module with Node.js passes Node's own (see the end of
  // the module).
  function beginRun(program, options) {
    staticFields.clear();
    callState.files = program.files;
    callState.sites = program.sites;
    const stdout = options.stdout ?? lineWriter(options.trace ?? ((line) => console.log(line)));
    const stderr = options.stderr ?? lineWriter((line) => console.error(line));
    Object.assign(host, {
      stdout, stderr,
      stdoutBytes: options.stdoutBytes ?? null,
      fileReaders: new Set(),
      input: { buf: new Uint8Array(0), pos: 0, end: false },
      readStdin: options.stdin ?? (() => null),
      args: options.args ?? [],
      env: options.env ?? {},
      cwd: options.cwd ?? (() => "/"),
      platform: options.platform ?? "browser",
      color: options.color ?? false,
      fs: options.fs ?? null,
      tempDir: options.tempDir ?? (() => "/tmp"),
    });
    callState.depth = 0;
    faultState.fatal = false;
    return () => {
      callState.depth = 0;
      faultState.fatal = false;
      for (const reader of host.fileReaders) {
        try { host.fs.closeSync(reader.fd); } catch (e) {}
        reader.fd = null;
      }
      host.fileReaders.clear();
      if (stdout.flush) stdout.flush();
      if (stderr.flush) stderr.flush();
    };
  }

  function run(program, options = {}) {
    const finish = beginRun(program, options);
    try {
      return requireValue(program.main(program.entrySite), program.entrySite);
    } catch (e) {
      throw e instanceof RSError ? report(e) : e;
    } finally {
      finish();
    }
  }

  //@section async
  let taskSession = null;

  function scheduleTask(ms, callback, site, name) {
    if (ms < 0) fail(CODES.nativeFailed, site, name + ": delay must be nonnegative", "RangeError");
    const task = { when: performance.now() + ms, order: taskSession.order++, callback, site, state: "pending", error: null };
    taskSession.pending.push(task);
    taskSession.sorted = false;
    return task;
  }

  async function runNextTask() {
    const { pending, failures, delay } = taskSession;
    if (!taskSession.sorted) {
      pending.sort((a, b) => b.when - a.when || b.order - a.order);
      taskSession.sorted = true;
    }
    const task = pending.pop();
    for (let remaining; (remaining = task.when - performance.now()) > 0;) {
      await delay(Math.min(INT_MAX, Math.ceil(remaining)));
    }
    task.state = "running";
    try {
      await task.callback(task.site);
    } catch (error) {
      if (!(error instanceof RSError)) throw error;
      task.error = error;
      failures.add(task);
    } finally {
      task.state = "done";
      task.callback = null;
    }
  }

  async function awaitTask(task, site, name) {
    if (task.state === "running") fail(CODES.nativeFailed, site, name + ": task is already running", "ArgumentError");
    while (task.state === "pending") await runNextTask();
    if (task.error !== null) {
      taskSession.failures.delete(task);
      throw task.error;
    }
  }

  // Wrap synchronous results too, so a RuneScript field named "then" is
  // never treated as a Promise continuation.
  async function awaitResult(result) {
    if (result instanceof Promise) return (await result) ?? { value: undefined };
    return { value: result };
  }

  async function runAsync(program, options) {
    if (typeof process === "undefined" || typeof process.getBuiltinModule !== "function" ||
        !process.release || process.release.name !== "node") {
      throw new Error("programs that use std:async require Node.js");
    }
    if (taskSession !== null) throw new Error("an async RuneScript run is already active");
    const finish = beginRun(program, options);
    taskSession = {
      pending: [], failures: new Set(), sorted: true, order: 0,
      delay: process.getBuiltinModule("node:timers/promises").setTimeout,
    };
    try {
      const result = await awaitResult(program.main(program.entrySite));
      const code = requireValue(result.value, program.entrySite);
      while (taskSession.pending.length > 0) await runNextTask();
      for (const task of taskSession.failures) throw task.error;
      return code;
    } catch (e) {
      throw e instanceof RSError ? report(e) : e;
    } finally {
      taskSession = null;
      finish();
    }
  }

  async function aupdAsync(a, i, f, site) {
    const result = await f(a[checkIndex(a, i, site)]);
    a[checkIndex(a, i, site)] = result.value;
  }

  async function fupdAsync(o, k, f) {
    o[k] = (await f(o[k])).value;
  }

  async function staticGetAsync(init, site) {
    const entry = staticFields.get(init);
    if (entry) {
      if (entry.initializing) fail(CODES.nativeFailed, site, "cyclic static field initialization");
      return entry;
    }
    staticFields.set(init, { initializing: true });
    try {
      const result = await awaitResult(init(site));
      staticFields.set(init, result);
      return result;
    } catch (error) {
      staticFields.delete(init);
      throw error;
    }
  }

  async function staticSetAsync(init, site, value) {
    await staticGetAsync(init, site);
    staticFields.set(init, await awaitResult(value()));
  }
  //@end

  return {
    addI,
    subI,
    mulI,
    divI,
    modI,
    addU,
    subU,
    mulU,
    divU,
    modU,
    arN,
    arW,
    ga,
    shift,
    f32str,
    cast,
    isNaN: Number.isNaN,
    isFinite: Number.isFinite,
    newError,
    thrown,
    caught,
    isA,
    fatal: () => faultState.fatal,
    enter,
    leave,
    unwind,
    trace,
    native,
    nativeCallback,
    requireValue,
    showNullable,
    RSError,
    run,
    //@section async
    runAsync,
    scheduleTask,
    awaitTask,
    awaitResult,
    aupdAsync,
    fupdAsync,
    staticGetAsync,
    staticSetAsync,
    //@end
    aget,
    aset,
    aupd,
    setNew,
    setAppend,
    apop,
    ainsert,
    aremove,
    aslice,
    aindex,
    areverse,
    asort,
    strLess,
    withField,
    structEq,
    Obj,
    staticGet,
    staticSet,
    fupd,
    //@section extern
    ext,
    registerExternObject,
    externObjectArgument,
    externObjectResult,
    //@end
    std,
    //@section dom
    signal,
    windowWidth,
    windowHeight,
    historyLength,
    windowPixelRatio,
    windowScrollX,
    windowScrollY,
    windowURL,
    documentTitle,
    windowScrollTo,
    windowOnResize,
    windowOnScroll,
    documentOnVisibility,
    historyOnPop,
    documentSetTitle,
    historyPush,
    historyReplace,
    storageRemove,
    storageSessionRemove,
    documentHidden,
    clipboardAvailable,
    documentExists,
    storageHas,
    storageSessionHas,
    domHasSlot,
    documentQuery,
    domSlot,
    historyGo,
    historyBack,
    historyForward,
    storageGet,
    storageSessionGet,
    domContext,
    storageSet,
    storageSessionSet,
    domProvide,
    domProvideSignal,
    clipboardReadText,
    clipboardWriteText,
    domCompose,
    domChild,
    domNamed,
    domChildren,
    signalArray,
    signalMap,
    signalSet,
    domDispatch,
    domTimeout,
    domInterval,
    domFrame,
    devSession,
    eventDetail,
    bindClass,
    bindStyle,
    scopedCSS,
    computed,
    domEffect,
    domBatch,
    domUntrack,
    domCleanup,
    domNextTick,
    domUpdate,
    el,
    text,
    attr,
    bindText,
    bindNode,
    bindComponent,
    bindAttr,
    on,
    when,
    each,
    keyedEach,
    renderApp,
    domUnmount,
    domRef,
    attachRef,
    inputField,
    bindInput,
    domFocus,
    domScroll,
    domMount,
    domDestroy,
    routerRoute,
    routerFallback,
    routerParam,
    routerQuery,
    routerPath,
    routerStop,
    routerMount,
    routerNavigate,
    routerReplace,
    //@end
  };
}
// ---- end of RuneScript runtime --------------------------------------------

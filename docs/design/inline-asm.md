# Inline assembly proposal

**Status** · Proposed for language-owner approval. Repository evidence is in the [reconnaissance report](inline-asm-recon.md).

## Design choice

| Option | Advantages | Cost and limits |
| --- | --- | --- |
| Statement block with explicit output bindings, such as `asm { … }` with declared destination variables | Supports multiple results and intermediate use. Familiar for instruction sequences. | Requires initialization, aliasing and mutation rules for destination places. A terminal statement variant would need special return-flow and unwind handling. |
| Typed expression with a single result, used in an ordinary return | Reuses RuneScript return checking, conversions, and epilogues. Named inputs and a single write-only-until-initialized output make the boundary small enough to verify. | Each executed block produces one value and ends that helper's path. If callers need additional work, they compose it in RuneScript. |
| Raw NASM payload with named constraints and declared clobbers | Preserves familiar assembly spelling and permits broader use of x86-64. | Register aliases, implicit operands, directives, macro expansion, memory effects, and control flow can invalidate a declared contract. An opaque payload would also push source diagnostics into the assembler pipeline. |

Use the typed expression with a constrained Intel-style instruction body and an explicit architecture. Require the architecture in source so changing the build profile cannot reinterpret the payload. Allowing a typed local initializer, multiple outputs, raw physical-register operands, or other architectures would require a separate design.

## Syntax and placement

```actionscript
package main;

private int32 swapBytes(int32 input) {
    return asm x86_64(int32) {
        value = {input};
        mov out, value;
        bswap out;
    };
}

protected int main() {
    trace(swapBytes(0x01020304));
    return 0;
}
```

The example prints `67305985`. The architecture name `x86_64` is a source identifier. The corresponding CLI profile is spelled `x86-64`.

```ebnf
asm-expression = "asm" architecture "(" type ")" "{" { binding }
                 { instruction ";" } "}" ;
architecture   = identifier ;
binding        = identifier "=" "{" expression "}" ";" ;
instruction    = identifier identifier [ "," identifier ] ;
```

Recognize contextual `asm` at an expression start when followed by an architecture identifier and an opening parenthesis. Existing identifiers and calls such as `asm(x)` keep their meaning. A misspelled architecture parses and receives an architecture diagnostic. A brace immediately after an identifier named `asm` keeps its existing meaning, including in a condition or a struct literal. If that token sequence is invalid in context, the existing parser diagnostic applies. The ordinary token stream handles identifiers, punctuation, positions, and RuneScript comments (`//` and `/* … */`). Semicolons end instructions, and line breaks are whitespace. Mnemonics are lowercase and operand names are case-sensitive.

Inside the assembly body, an identifier followed by `=` starts an input binding. Put the RuneScript expression inside its own braces and finish the binding with a semicolon. Place all bindings before the first instruction. A binding can pass a parameter, a local, a literal, or a call result.

The block must be the entire returned expression after stripping parentheses, or the immediate operand of one ordinary explicit cast whose result is returned. Parentheses may surround the block or cast. The enclosing declaration must be a named, top-level RuneScript function definition with an explicit result. The checker rejects it in any top-level entry candidate named `main` using the same declaration category as `checker.entry`, even if that candidate also has a bad signature or competes with another `main`. The checker identifies declarations structurally, without comparing formatted names. Nested functions, lambdas, methods, constructors, initializers, and other expression positions are outside the initial placement rule. Returns in ordinary nested control blocks of an eligible function qualify. Multiple blocks in the same function are legal on separate return paths. Existing return checking still requires all relevant paths to return, and native restrictions on returns through `finally` still apply.

## Typed boundary

- The header declares the result type. The body binds one or two named inputs. The MVP admits exact `int32` and `uint32`. Each input has the same concrete type as the declared result, with contextual checking for untyped integer literals, including range validation. Input identifiers are unique and `out` is reserved in the body. Each binding expression is evaluated once, in source order, in the enclosing RuneScript lexical scope. The bound names are read-only operands available to the instructions alongside `out`.
- For a direct return, the block result must be identical to the function result. A different result requires an ordinary cast around the block to the helper’s exact declared type, for example `return (int64) asm x86_64(int32) { value = {input}; mov out, value; };`. Use the existing checked conversion rules and the existing native conversion support. In particular, the initial native implementation can use signed-to-signed and unsigned-to-wider-signed casts for integer results. For a cast immediately around an assembly expression, give a source-located diagnostic if the native conversion is unavailable. Leave the rest of native cast support unchanged. Normal RuneScript validation applies to casts within input expressions.
- `int`, `uint`, other integer widths, floats, booleans, chars, pointers/references, strings, function values, structs and other aggregates, and void are excluded from the assembly interface. Bits from a typed null are never passed to the instruction body. Lower each input through the usual value requirement, keeping the existing elisions for expressions already known to produce a value. A typed-null operand follows the existing null fault path at its source expression before the first instruction. The output is always a concrete value. The surrounding helper can use other types in ordinary code where already supported.
- The body operates on 32-bit patterns. `mov`, `bswap`, and the Boolean bit operations below are total over those patterns. Each final pattern is representable in the declared result type. The initial set has no arithmetic operations that wrap, shift-count masking, divide faults, or unchecked RuneScript numeric conversions. An `unsafe` modifier would not change the validated contract, so the proposal uses the explicit `asm` syntax and architecture as the marker. The programmer remains responsible for the algorithm and for choosing a compatible build profile for any surrounding runtime code.

## Instruction and ABI contract

| Accepted form | Effect |
| --- | --- |
| `mov out, inputName` | Copies a read-only input and initializes the output. May reset an already initialized output. |
| `and out, inputName`, `or out, inputName`, `xor out, inputName` | Reads and updates the initialized output and reads the input. Changes arithmetic flags. |
| `not out`, `bswap out` | Reads and updates the initialized output. Preserves flags. |

These forms are a closed allowlist, with one compiler-owned instruction descriptor per mnemonic. The checker rejects empty bodies, code reading `out` before initialization, writes to inputs, unbound operands, and instructions with the wrong arity or operand roles. The verifier repeats those checks on typed operand indices and opcode enums. A linear pass proves that every accepted sequence falls through with an initialized result. The grammar and allowlist exclude labels, branches, calls, returns, directives, sections, data declarations, macros, prefixes, immediates, explicit register names as physical locations, memory operands, stack instructions, system calls, privileged instructions, and instructions with other implicit operands. User-provided names never reach NASM.

At the return-value emission point, use ECX and EDX for the two read-only inputs and EAX for `out`. Evaluate and require the inputs before setting their final registers. For two inputs, push the first canonical value with the existing temporary accounting, evaluate the second into RAX, move its low 32 bits into EDX, then pop the first into RCX. For one input, move it from EAX to ECX. The temporary is live only during input evaluation, which can call functions and use volatile scratch. The emitter can keep the first input in EAX when it initializes `out`, and can encode a checked constant second input as a compiler-generated immediate. Reuse the emitter's ordinary call alignment, exception unwinding, and `checkStack` accounting. The emitted instruction region preserves RSP exactly and does not assume its alignment. It neither uses memory nor reserves storage in the red zone.

The emitter owns the full overlap and clobber model. EAX is the declared output and writes its parent RAX. RCX/RDX are private operand setup scratch, with all aliases unavailable to the surrounding emission while allocated. Treat the arithmetic flags as dead across the boundary. The instructions `and`, `or`, and `xor` change CF, OF, SF, ZF, and PF, with AF undefined. No admitted instruction reads incoming flags or changes DF, vector state, or other control state. Neither the region nor its input mapping uses R12–R15, RBP, RBX, or the other preserved locations. Signed results are canonicalized with `movsxd rax, eax`. Unsigned results are already zero-extended by the write to EAX. Return handling or the outer cast then consumes the canonical value normally.

User clobber and memory declarations are outside the initial grammar. The descriptor and fixed mapping express the complete effects and make omissions impossible in a valid node. Source clobber declarations, memory access, extra scratch registers, and calling conventions for embedded calls would each require a new contract.

## Targets

| Entry point | Proposed behavior |
| --- | --- |
| `check` and language server | Parse and type-check, including placement and instruction semantics. These have no selected execution architecture. |
| `build --target asm`, x86-64 profiles | Emit validated Linux x86-64 NASM, including for v2/v3/v4 profiles. Initial instructions are available on baseline x86-64. |
| `build --target native`, x86-64 profiles | Same emission, then the existing Linux NASM/glibc link flow. |
| `--arch native` | Follow the same emitter selection used by `asmgen.EmitFor`. Permit the feature when CLI/profile validation succeeds and the selected emitter is x86-64. Reject it when selection resolves to x86 on Go 386. |
| `--target asm` / `native`, x86 | Reject with `ASX-TARGET-006` before code emission or toolchain invocation. |
| Go closure VM, direct evaluator, register VM | Reject with `ASX-TARGET-006` before any VM compilation, register fallback, or evaluation. |
| JavaScript, web, dev | Reject with `ASX-TARGET-006` before reachability, prerendering, or artifact generation for the offending program. |
| WASM build / browser runner | Reject with `ASX-TARGET-006` before staging. The browser runner's shared VM driver likewise rejects supplied source before execution. |

Apply target rejection to every validated block in the loaded program, including imported or uncalled helpers. This deliberately gives the explicit architecture boundary the same meaning regardless of optimizer reachability. A future backend may support a new architecture and instruction descriptor while retaining the typed boundary. Do not infer an instruction-level translation between architectures.

## Integration and impact

1. **Parse.** Add spanned `ast.AsmExpr` with architecture, result type, bindings, and tokenized instruction operands in `internal/ast/ast.go`. Hook contextual recognition into `internal/parser/parser.go` (`primary` and a dedicated body parser) without changing the keyword list. Add children for binding expressions and the type in `internal/lsp/walk.go`. Preserve lexer diagnostics and the parser's first-error convention.
2. **Check.** Add a semantic handler in `internal/checker` through `exprInner` and `returnStmt`. Track the active eligible function declaration across `funcBody` and `saveFuncState`. Permit only the block identified by the current return shape, so operands cannot contain another block. Reuse type resolution, the numeric-constant checks, and normal return assignment. Record checked opcode and operand bindings and stable source sites in `checker.Info`. Warnings and navigation must see input references through the regular binding-expression check.
3. **Lower and verify.** Add `ir.InlineAsm` in `internal/ir/ir.go` with an architecture enum, concrete result, ordered `[]Expr` of validated inputs, opcode/operand records, and source sites independent of `Program.Spans`. Share the closed instruction descriptor between checker and verifier through an internal package with no backend dependencies. `lowerer.expr` in `lower.go` preserves the node, wraps inputs with the normal value requirement and keeps any explicit `Convert`. `verifier.stmt` admits the node only at the root of a qualifying return or directly under its conversion. Other expression contexts reject it. Track the owning `*ir.Func` and top-level program membership so the rule is checked independently of names and cannot be bypassed in the entry or a referenced nested function. Recheck concrete types, no-null input shape, input count, operand indices, initialization, and instruction effects. Verify the entry body even in malformed directly constructed IR, using the existing seen set.
4. **Traverse and preserve order.** Update `internal/ir/walk.go` to visit binding values in source order. That exposes referenced functions and locals to `jsgen.reachable`, route ownership, prerendering, and `x64.planRegisters`. Audit `structUses.check` in `internal/asmgen/arch/x86-64/structopt.go` and use its existing conservative stop behavior for the new node initially. Keep the block and its ordered input evaluations intact. A future optimizer must preserve input calls and faults and avoid moving operations through the block without checking its modeled effects. Instruction spans are available for diagnostics and optional future native debug mapping. The MVP emits no new debug format.
5. **Gate targets.** Add a common checker-info target check and call it from `driver.RunInput`, `driver.CheckWASMInput`, `jsbuild.BuildMapInput`, and `cmd/runescript.buildNative` after source checking and before lowering or writing artifacts. Factor native profile resolution in `internal/asmgen/asm.go` so the source gate and `EmitFor` use the same decision. Keep defensive guards in the direct IR interfaces `jsgen.GenerateMap`, `asmgen.EmitFor` for x86, and the runtime entry points in `internal/runtime/runtime.go` including `CachedRunner`. A shared IR query can use `Program.Funcs` plus `Entry` and `ir.Walk` after verification, since valid assembly can only appear in eligible top-level bodies. Return a structured diagnostic where the interface permits it, or a diagnostic as the existing error result. For a cached runner, resolve compatibility once at construction. Explicit compiler/evaluator rejection for the new node prevents a future caller from treating it as ordinary unsupported register code and falling back to closure execution.
6. **Emit.** Add the x86-64 emission case in `internal/asmgen/arch/x86-64/asm.go`. Use fixed formatter cases for validated instructions, existing input expression generation, and the normal return path. NASM remains the assembler used by `asmgen.Link`. It should never have to parse user-supplied source text from the block.

## Diagnostics

Use `diagnostics.New` or the existing parser/checker error helpers with `WithHelp`. Proposed IDs below are free in `internal/diagnostics/diagnostics.go`. For a well-formed program, report source constraints in checking before evaluating target compatibility. Sort compatibility errors by the source position of their blocks and display them through the same CLI/LSP rendering as other diagnostics.

| Code | Failure and primary span | Help |
| --- | --- | --- |
| `ASX-PARSE-001` | Malformed header, bindings, operands, delimiters, or body syntax, including a binding without expression braces or after the first instruction, at the unexpected token | Show `name = {expression};` for a malformed binding. For a late binding, move it before the first instruction. |
| `ASX-ASM-001` | Block inside top-level `main`, at `asm` | Move the instructions to a top-level helper and call it from `main`. |
| `ASX-ASM-002` | Wrong declaration or return position, at `asm` | Return the block directly or through one explicit cast from an eligible helper. |
| `ASX-TARGET-006` | Source architecture conflicts with selected target, at the architecture identifier | Name the selected target and show the supported x86-64 CLI invocation. |
| `ASX-ASM-003` | Unsupported architecture identifier, at that identifier | Use the supported source architecture `x86_64`. |
| `ASX-ASM-004` | Unsupported mnemonic, arity, or instruction form, including a stack instruction or a directive that parses as an instruction, at the mnemonic or first invalid token | List the accepted forms. Lexically invalid characters retain their `ASX-LEX-*` errors. |
| `ASX-ASM-005` | Output missing or read before initialization, at the closing brace or offending operand | Initialize `out` with `mov out, inputName;` before reading it. |
| `ASX-ASM-006` | Result type unsupported, direct return mismatch, or unavailable native outer cast, at the result or cast type | Show the exact expected result or the supported explicit conversion. |
| `ASX-ASM-007` | Invalid binding count, duplicate/reserved name, wrong input type or width, at the binding or its expression | Use one or two distinct named inputs of the declared exact type. Literal range errors retain their ordinary codes. |
| `ASX-ASM-008` | Undeclared operand or write to an input, at the offending operand. A hardware register name used without a binding is an undeclared operand | Use a declared input and `out`. The compiler assigns registers and derives clobbers. |

An output-type omission that prevents parsing uses `ASX-PARSE-001`. For a parseable assembly expression, both the malformed return contract and an unsupported outer cast are assembly-specific diagnostics. Ordinary outer-cast type errors should retain existing codes, such as `ASX-TYPE-017`, where appropriate. A bad instruction rejected by NASM after successful validation would be a compiler or toolchain problem.

## Verification plan

- **Lexer and parser.** Validate token locations, comments, whitespace, contextual recognition versus an existing function named `asm`, cast and parenthesis handling, and each malformed header/body form. Cover a braced call with arguments, nested braces in a RuneScript expression, missing binding braces or semicolon, a binding after the first instruction, and bindings placed in the header. Cover EOF and bad characters using existing first-error behavior.
- **Checker.** Exercise valid branch-local returns, an exact output or explicit conversion, and an entry in another loaded file. Cover an invalid `main` signature, each excluded declaration and placement, 32-bit nominal and signedness mismatches, and out-of-range constants. Add cases for unknown or duplicate operands, invalid input counts, uninitialized output, and rejected mnemonics, writes, directives, and memory or stack syntax. Use error fixtures with `// expect: CODE line:col` and rendered diagnostic assertions for filename, underline and help. Include Unicode before a diagnostic and an imported source site.
- **IR.** Assert opcode enums, source sites even without statement maps, normalized bindings, input order, a normal `Return` and optional `Convert`, and traversal into every binding. Programmatically build malformed nodes with invalid types, wrong arity, bad operand index, missing null checks, illegal placement, and missing output initialization. Verify direct IR consumers fail before generating code or executing it on unsupported targets.
- **Target rejection.** Test both VM engines, direct runtime paths, JavaScript build, web build and dev error propagation, WASM preflight and runner gate, and both x86 build modes. Include unreachable/imported blocks. Assert `ASX-TARGET-006`, precise sites, and no output from the failed program. Exercise native architecture resolution for the x86-64 profiles and both host-width choices of `native` at a testable resolution boundary. Unsupported-target tests should run without NASM, multilib, or the browser toolchain.
- **Native integration.** Emit assembly and run linked x86-64 programs when Linux, NASM, and glibc-targeting `cc` are available. Check exact values and statuses with an independent byte-permutation/bitwise oracle. Include signed negative results, high-bit unsigned results, both operand counts, allowed casts including a failing checked signed narrowing cast, and observable evaluation order when operands call functions. Check that a typed-null first operand faults before evaluating the second. Cover a caller with hot integer locals in R12–R15, a hot loop bound, and a subsequent C-backed operation. Inspect scoped disassembly for allowed register writes and a balanced spill around input evaluation. Use an instrumented test build to assert stack canaries and alignment at a subsequent C call. Test a frame near the temporary limit and a fault unwinding across input evaluation. Exercise the ordinary native register/struct optimization paths. Verify behavior and check the relevant instructions in isolation.
- **Docs.** Add an explicit native-target annotation to complete guide fences and teach `tests/docs_test.go` to check and emit them through the native x86-64 path without a linker dependency. Link and run the canonical example in native integration tests. Document the IDs in `docs/guide/08-diagnostics.md` and the feature in `docs/guide/26-native-compilation.md`. Follow the existing English-source static-doc sync and translation process when publishing the approved feature.

## Benchmark plan

Use a byte-swap workload over a precomputed deterministic input buffer. Compare ordinary RuneScript through both execution engines, the same source through compiler-generated native code, an equivalent RuneScript helper using the inline block, and a handwritten NASM reference using the same Linux hardware and compatible call boundary. A checked signed arithmetic decomposition into base-256 digits is a candidate ordinary RuneScript baseline. Use a nonnegative data range where all three implementations have the same documented result, for example values whose first and last bytes are at most 127. Validate edge patterns including negative signed outputs separately in the correctness suite. Avoid relying on RuneScript bit operators for the generated-native baseline until those operators have native lowering. Maintain equivalent buffer traversal, result checksums, and call frequency. Keep initialization, output, and allocation outside the timed kernel. If a handwritten reference uses a different calling convention or amortizes calls differently, report that measurement separately.

Follow the suite's golden-output verification and repeated measurements. Measure end-to-end cold execution and a warmed batched kernel separately. Record input count and seed, full commands and compiler/profile flags, CPU and OS, toolchain versions, warm-up and repetitions, median and variability. Include the null-check, call and spill costs that the emitted native program actually pays. Inspect instructions to explain measurements after checking output equality. Report timing results before making any performance claim.

## Milestones and approvals

| Milestone | Exit check |
| --- | --- |
| Design approval | Owner approves the decisions below. |
| Parser and AST | Parser/lexer tests pass and the recognized feature reports the existing not-implemented diagnostic until the semantic path is ready. |
| Checking and target policy | Placement, types, instruction validation, and target rejection are tested. Eligible native builds still fail closed pending IR and emission. |
| IR and guards | Verifier, walker, source-span and direct-consumer rejection tests pass. Native emission stays gated. |
| x86-64 MVP | Assemble, link and execute fixtures. Pass ABI, exception, exact-output and unsupported-target tests. |
| Guide and measurement | Native examples compile through the documentation suite and benchmark results report observed performance. |
| Expansion | Revisit additional widths, architectures, ordinary expression positions, memory, or richer constraints against a new verification plan. |

## Owner decisions before implementation

1. Approve contextual syntax, explicit `x86_64`, and scope limited to direct returns or a single explicit cast in top-level helpers.
2. Approve exact `int32`/`uint32` operands, one or two named read-only inputs bound at the start of the body, one `out`, and the existing native cast boundary.
3. Approve the initial instruction set and the compiler-derived clobber contract, including the lack of source memory or clobber declarations.
4. Approve rejecting blocks anywhere in the loaded program on unsupported targets, including unreachable functions, while keeping plain `check` target-neutral.
5. Approve the proposed diagnostic grouping and the documentation test marker when the implementation is scheduled.

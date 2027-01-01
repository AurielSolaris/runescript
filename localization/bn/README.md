<!-- source: README.md @ 298a2e7 -->

> এটি [ইংরেজি README](../../README.md)-এর অনুবাদ। দুটির মধ্যে পার্থক্য থাকলে ইংরেজি সংস্করণটিই সঠিক বলে ধরা হবে। অনুবাদটি AI-এর সাহায্যে করা এবং লেখক নিজে যাচাই করেছেন; সংশোধন সাদরে গ্রহণ করা হয়।

<p align="center">
  <img src="../../assets/runescript.png" alt="RuneScript লোগো: বিদ্যুতের রেখা-সহ রুন-শৈলীর একটি তুষারকণা" width="160">
</p>

<h1 align="center">RuneScript</h1>

<p align="center">ActionScript থেকে অনুপ্রাণিত, Go-তে তৈরি একটি স্ট্যাটিক্যালি টাইপড, সাধারণ-উদ্দেশ্যের প্রোগ্রামিং ভাষা।</p>

<p align="center"><a href="../../README.md" lang="en">English</a> · <strong>বাংলা</strong> · <a href="../heb/README.md" lang="he">עברית</a> (হিব্রু)</p>

---

RuneScript ActionScript-এর পরিচয় ধরে রাখে (`package`, `trace`, `int`/`uint`,
`public`/`protected`/`private`), তবে সিনট্যাক্স বদলে C-পরিবারের ধাঁচে নিয়ে
এসেছে: টাইপ লেখা হয় নামের আগে, প্রতিটি ফাংশন `function` কিওয়ার্ডের বদলে
একটি অ্যাক্সেস মডিফায়ার দিয়ে শুরু হয় (`public int add(int a, int b)`), আর
সেমিকোলন বাধ্যতামূলক। এর টাইপ-চেকিং কঠোর: কোনো কিছুই নিজে থেকে `any` হয় না,
আর সাইনড ও আনসাইনড পূর্ণসংখ্যা কখনো নিঃশব্দে মিশে যায় না।

RuneScript একটি স্বতন্ত্র CLI থেকে চলে, JavaScript মডিউল তৈরি করতে পারে,
এবং একাধিক পেজের স্ট্যাটিক সাইট বিল্ড করতে পারে। raylib গ্রাফিক্স ডেস্কটপে
চলে এবং WebAssembly দিয়ে ব্রাউজারে চলে।

```actionscript
package main;

public void sayHi(string message, int times) {
    for (int i = 0; i < times; i++) {
        trace(message);
    }
}

protected int main() {
    sayHi("Hello world", 3);
    return 0;
}
```

## অবস্থা: `1.0.0-dev`

**এখন যা কাজ করে**, এবং টেস্ট দিয়ে যাচাই করা:

- প্যাকেজ; `public|private|protected <type> <name>(…)` আকারে ঘোষিত ফাংশন; রিকার্শন;
  প্রবেশবিন্দু `protected int main()`, যার ফল এক্সিট স্ট্যাটাস
- নেস্টেড ফাংশন, প্রোটোটাইপ, ফাংশন টাইপ (`int(int, int)`), কলব্যাক এবং ল্যাম্বডা (`(int a) => a * 2`)
- `int`/`sint`, `uint`, `bool`, `string`, `void`
- ভেরিয়েবল, `=`, `+= -= *= /= %=`, `++`/`--`। `int n;` শুরু হয় `int.null` দিয়ে।
  `n.isNull` দিয়ে অনুপস্থিতি পরীক্ষা করুন। নেস্টেড ব্লকে শ্যাডোইং করলে সতর্কবার্তা আসে।
- গাণিতিক, তুলনা ও লজিক্যাল অপারেটর
- `if`/`else if`/`else`, `while`, `for`, `break`, `continue`, `return`
- `trace(...)`
- স্ট্যান্ডার্ড লাইব্রেরি: `use "std:string";` দিয়ে Go-র `strings` ফাংশনগুলো পাওয়া যায়, যেমন `string.toUpper(s)`
- একাধিক ফাইলের প্রোগ্রাম: `use "geom";` লোড করে `geom/*.rsm`-এর প্যাকেজ, আর
  `use "./lib/x.rsc";` লোড করে একটি ফাইল; `public`/`protected`/`private` প্রয়োগ
  করা হয় ([গাইড](docs/guide/12-packages-and-files.md))
- `float` (ডিফল্ট float32, মান না হারিয়ে প্রশস্ত হয়), `float32`, `float64`;
  ActionScript-এর মতোই `NaN` ও `Infinity` সহ IEEE 754
- যাচাইকৃত C-ধাঁচের রূপান্তর: `(int) 64.3`, `(float) "64.7"`, `(uint) n`
  ([গাইড](docs/guide/13-floats-and-conversions.md))
- নির্দিষ্ট প্রস্থের পূর্ণসংখ্যা `int8` … `uint64` (JavaScript-এ ৬৪-বিটের মান BigInt),
  `_` বিভাজকসহ হেক্স/বাইনারি/অক্টাল লিটারাল, বিট অপারেটর, এবং `std:math`, যার ফল দুটি
  টার্গেটে বিট-বিট এক ([গাইড](docs/guide/18-numbers.md))
- স্ট্রাক্ট: `Point{x: 1, y: 2}` দিয়ে তৈরি মান-টাইপ, অ্যাসাইনমেন্টে কপি হয়, ফিল্ড ধরে তুলনা
  হয় ([গাইড](docs/guide/19-structs.md))
- ক্লাসে একক ইনহেরিট্যান্স, আলাদাভাবে ঘোষিত নির্দিষ্ট ইন্টারফেস, `static` সদস্য, মেথডকে মান হিসেবে ব্যবহার, এবং গেটার ও সেটার সমর্থিত। [ক্লাসের গাইড](../../docs/guide/24-classes.md)
- ওয়েব টেমপ্লেটে টাইপ-যাচাই করা প্রপার্টিসহ কম্পোনেন্ট ট্যাগ ও কী-সহ `$foreach` আছে। `std:string`-এ `cut`, বিল্ডার ও রিপ্লেসার আছে।
- `--target native` সমর্থিত প্রোগ্রামকে Linux x86 ও x86-64 এক্সিকিউটেবলে কম্পাইল করে। ডেস্কটপ গ্রাফিক্সে `rune:gfx` ও `rune:gui` আছে এবং `--target wasm` দিয়ে ব্রাউজারের জন্য গেম তৈরি করা যায়।
- স্ক্রিপ্টের জন্য লেখা ও তালিকা: স্ট্রিংয়ের জন্য `+` ও `$"{count} files"`, `char`,
  এবং সীমা-যাচাই করা ইনডেক্সসহ `Array<T>`, নেস্টেড অ্যারে, `for each (T x in a)` লুপ,
  স্লাইস, খোঁজা ও স্থিতিশীল সাজানো ([গাইড](docs/guide/16-text-and-arrays.md));
  `std:string` Go-র `strings` প্যাকেজ জুড়ে আছে, `split`, `fields`, `join` ও
  কলব্যাকসহ ([গাইড](docs/guide/10-std-string.md))
- ActionScript-ধাঁচের এরর: `throw new RangeError("…")`,
  `try`/`catch (Error e)`/`catch (e)`/`finally`; রানটাইম এররও ধরা (catch) যায়
  ([গাইড](docs/guide/14-errors.md))
- অবস্থান-সহ ডায়াগনস্টিক দিয়ে কম্পাইল-টাইম টাইপ-চেকিং, যার মধ্যে সাইনড → আনসাইনড
  অ্যাসাইনমেন্ট প্রত্যাখ্যানও আছে
- পূর্ণসংখ্যার ওভারফ্লো ও শূন্য দিয়ে ভাগ রানটাইম এরর হিসেবে জানানো হয়, কখনো
  নিঃশব্দে ঘুরে (wrap) যায় না; `int`/`uint`-এর মধ্যবর্তী ফল হুবহু প্রশস্ত হয়, তাই
  `big * big / big` কাজ করে ([গাইড](docs/guide/04-operators.md))
- দুটি টার্গেটেই ফাইল, ইনপুট ও আউটপুট: `std:io` (নতুন লাইন ছাড়া প্রিন্ট, লাল এরর ও
  হলুদ সতর্কবার্তার লাইন, স্ট্যান্ডার্ড ইনপুট), `std:process` (আর্গুমেন্ট, এনভায়রনমেন্ট),
  `std:fs` (লেখা ও বাইনারি ফাইল, ডিরেক্টরি), এবং `std:path` (Node.js-এর path-এর নিয়ম, RuneScript-এর
  রানটাইমে বাস্তবায়িত) ([গাইড](docs/guide/20-files-and-input.md))
- `std:json` দিয়ে JSON: `json.parse`, যাচাই করা পড়া (`json.get`, `json.asInt`, …), তৈরি
  করা ও `json.stringify`, দুই টার্গেটেই একই পার্সার ও একই এরর বার্তা ([গাইড](docs/guide/21-json.md))
- CSV, ম্যাট্রিক্স ও ভার্সন: `std:csv` (RFC 4180 পড়া ও লেখা), `std:matrix` (`Array<Array<float64>>`-এর
  ওপর গুণফল, ডিটারমিন্যান্ট, ইনভার্স ও লিনিয়ার সমীকরণ, দুই টার্গেটে বিট ধরে একই), আর `std:semver`
  (SemVer 2.0.0 ভার্সন, npm-এর মতো তুলনা ও মেলানো) ([গাইড](docs/guide/22-csv-matrix-semver.md))
- JavaScript-এ কম্পাইল (`runescript build`): একটি ES2015 মডিউল (সাথে BigInt ও `??`), যা ব্রাউজার ও
  Node.js-এ চলে এবং ইন্টারপ্রেটার যে প্রোগ্রাম চালাতে পারে তার প্রতিটিতে
  ইন্টারপ্রেটারের মতো হুবহু আচরণ করে ([গাইড](docs/guide/11-javascript.md))
- `rune:dom` দিয়ে ওয়েব পেজ: HTML ও SVG টেমপ্লেটসহ কম্পোনেন্ট, যাদের প্রতিটি এলিমেন্ট
  ও অ্যাট্রিবিউট কম্পাইলের সময় যাচাই হয়, এস্কেপ করা `{{ }}` লেখা, `$if`/`$elseif`/`$else`,
  ইভেন্ট, এবং রুন (সিগন্যাল), যা কেবল সেগুলোই আপডেট করে যেগুলো সেটি পড়েছে, ভার্চুয়াল
  DOM ছাড়া ([গাইড](docs/guide/15-web-pages.md))
- `extern` ঘোষণার মাধ্যমে JavaScript কল করা, হোস্ট-নিরপেক্ষ `rune:fs` সহ।
  JavaScript থেকে ফেরত আসা প্রতিটি মান তার ঘোষিত টাইপের সঙ্গে যাচাই করা হয়
- অব্যবহৃত ভেরিয়েবল, প্যারামিটার ও use, অগম্য কোড, ফেলে দেওয়া ফলাফল এবং শ্যাডোইংয়ের
  জন্য সতর্কবার্তা, `-Werror` ও `--allow <code>` সহ; টার্মিনালে এরর লাল ও সতর্কবার্তা
  হলুদ (`--color`)
- এডিটর সাপোর্ট: একটি ল্যাঙ্গুয়েজ সার্ভার, `runescript lsp`, যা লেখার সময়েই এরর, হোভার, সংজ্ঞায়
  যাওয়া, কমপ্লিশন ও আউটলাইন দেয়, সঙ্গে VS Code, Vim ও Neovim, আর Emacs-এর প্যাকেজ
  ([গাইড](docs/guide/23-editors.md), [editors/](../../editors/README.md))
- `runescript dev --devtools` দিয়ে কম্পোনেন্ট ও সিগন্যাল দেখুন। কোড বদলালে সামঞ্জস্যপূর্ণ সিগন্যালের মান বজায় থাকে।

**JavaScript সামঞ্জস্য নিয়ে:** RuneScript এখনো JavaScript-এর সঙ্গে পূর্ণ
সামঞ্জস্যের প্রতিশ্রুতি দেয় না। এটি যার প্রতিশ্রুতি দেয় তা হলো কঠোর কোড:
TypeScript তার ঘোষণাগুলোকে বিশ্বাস করে এবং মুছে ফেলে, কিন্তু RuneScript
JavaScript থেকে আসা প্রতিটি মান যাচাই করে, এবং এতে কোনো `any`, কোনো অন্তর্নিহিত
রূপান্তর বা কোনো যাচাইহীন কাস্ট নেই।

`extern` দিয়ে RuneScript অবজেক্ট JavaScript-এ পাঠিয়ে একই অবজেক্ট ফেরত পাওয়া যায়। অ্যারে ও কলব্যাকের আদান-প্রদান এবং NASM-এর অবশিষ্ট কাজের জন্য [রোডম্যাপ](../../docs/ROADMAP.md) দেখুন।


## ইনস্টল

Go 1.25 বা নতুনতর লাগবে ([go.dev/dl](https://go.dev/dl/)); ইনস্টলার সেটি যাচাই
করে, `runescript` CLI তৈরি করে এবং সেটি আপনার PATH-এ যোগ করে।

```sh
# Linux, macOS
curl -fsSL https://raw.githubusercontent.com/AurielSolaris/runescript/main/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/AurielSolaris/runescript/main/install.ps1 | iex
```

অপশন, আনইনস্টল করা, এবং ক্লোন থেকে ইনস্টল করার নিয়ম আছে
[শুরু করার গাইডে](docs/guide/01-getting-started.md)।

## সোর্স থেকে তৈরি ও চালানো

```sh
go build -o runescript ./cmd/runescript
./runescript run examples/hello.rsc
./runescript check examples/signedness_error.rsc   # shows a compile-time error
./runescript build examples/fizzbuzz.rsc            # writes examples/fizzbuzz.js
node examples/fizzbuzz.js                         # runs it (Node.js 24+)
./runescript build --target web --extract-css -o site-dist examples/multi-page
./runescript build --target wasm -o game-web examples/native/keep-up.rsc
./runescript dev examples/fizzbuzz.rsc              # serves it, reloading on every save
./runescript run --watch examples/hello.rsc         # runs it again on every save
./runescript run examples/brainfuck.rsc examples/bf/hello.bf   # arguments follow the file
go test ./...
```

> RuneScript প্রোগ্রাম `.rsc` এক্সটেনশন ব্যবহার করে, আর প্যাকেজ ডিরেক্টরিতে থাকে
> `.rsm` ফাইল। Perl-এর মতো, এক্সটেনশন কেবল একটি প্রথা: CLI এবং ফাইল `use` যেকোনো
> নামের ফাইল গ্রহণ করে, যদি ফাইলটিতে RuneScript থাকে।

## পরীক্ষামূলক Android DEX ও APK

RuneScript সরাসরি ART-এর জন্য DEX তৈরি করে। [Android DEX গাইডে](../../docs/guide/57-android-dex.md) সমর্থিত বৈশিষ্ট্য ও পরীক্ষার পদ্ধতি দেওয়া আছে।

```sh
./runescript build --target dex -o classes.dex tests/testdata/dex/branch-call.rsc
```

Android SDK ও ডিবাগ কীস্টোর সেট আপ করে নেটিভ কাউন্টারের স্বাক্ষরিত APK তৈরি করুন।

```sh
runescript build --target apk --app-id org.example.runecounter \
  -o counter.apk examples/android/counter.rsc
```

[নেটিভ Android গাইডে](../../docs/guide/58-rune-android.md) ভিউ, মাল্টিডেক্স, স্বাক্ষর ও ডিভাইস পরীক্ষার বিবরণ আছে। [SQLite ও JNI গাইডে](../../docs/guide/60-android-room-jni.md) ডেটাবেস ও নেটিভ লাইব্রেরি ব্যবহারের পদ্ধতি আছে।

## নেটিভ বিল্ড ও Rune libc

লিনাক্সে ৩২-বিট x86 এবং ৬৪-বিট x86-64 এক্সিকিউটেবল তৈরি করা যায়। ৩২-বিট বিল্ডের জন্য ৩২-বিট glibc ডেভেলপমেন্ট ফাইল লাগবে। `--simd` ফ্ল্যাগ দিয়ে x86-এ SSE2 চালু করা যায়।

```sh
runescript build --target native --arch x86 -o rcat32 examples/rcat.rsc
runescript build --target native --arch x86-64 -o rcat64 examples/rcat.rsc
runescript build --target asm --arch x86 -o rcat32.asm examples/rcat.rsc
runescript build --target native --arch x86 --simd -o rcat32-simd examples/rcat.rsc
```

মেমরি, অ্যালোকেশন ও সংখ্যা রূপান্তরের বেঞ্চমার্ক চালাতে নিচের কমান্ড ব্যবহার করুন।

```sh
cc -O2 -march=native -I. bench/libc/memory.c -o /tmp/rs-bench-libc
taskset -c 2 /tmp/rs-bench-libc 8 32 128 512
```

```sh
taskset -c 2 sh bench/libc/run.sh
```

## টেস্ট

```sh
go test ./...                                  # unit, golden, docs, and CLI tests
go test ./tests -run '^$' -fuzz=FuzzCheck      # fuzz the parser and checker
go test ./tests -run '^$' -fuzz=FuzzRun        # fuzz the interpreter
```

টেস্ট-সংগ্রহে আছে:
- কম্পাইলারের প্রতিটি ধাপের ইউনিট টেস্ট;
- গোল্ডেন টেস্ট, যা প্রতিটি উদাহরণ চালিয়ে তার আউটপুট মিলিয়ে দেখে;
- এরর প্রোগ্রাম, যাদের প্রত্যাশিত ডায়াগনস্টিক লাইনের ভেতরেই
  `// expect: CODE line:col` হিসেবে লেখা থাকে;
- রানটাইম-এরর প্রোগ্রাম;
- ডিফারেনশিয়াল টেস্ট, যা প্রতিটি প্রোগ্রাম ইন্টারপ্রেটার ও Node.js দুটিতেই চালায়
  এবং হুবহু একই ফল চায় (`node` না থাকলে বাদ যায়);
- `extern` দিয়ে JavaScript কল করা প্রোগ্রাম Node.js-এ চালানো, ইচ্ছে করে ভুল মান
  ফেরত দেওয়া JavaScript সহ;
- তৈরি হওয়া JavaScript ES2015, `BigInt`, `??` ও মডিউলের চেয়ে নতুন কিছু ব্যবহার
  করে না, তার যাচাই;
- ডেভ সার্ভার, ফাইল ওয়াচার ও `run --watch`-এর টেস্ট;
- ডকুমেন্টেশনের প্রতিটি প্রোগ্রাম কম্পাইল হয় কিনা, এবং অনুবাদগুলো ইংরেজি পেজের প্রতিটি
  কোড ব্লক রাখে কিনা, তার যাচাই।

## বেঞ্চমার্ক

[`bench/`](../../bench/README.md)-এ RuneScript-এর Go ইঞ্জিন ও তৈরি JavaScript-এর
সঙ্গে TypeScript 1.0 RC-এর তুলনা আছে। সঠিকতা যাচাই করতে
`go run ./bench/rsbench verify` চালান। দুই পৃষ্ঠার ওয়েব বিল্ডের আকার ও DOM-এ
মাউন্ট করার সময় হাতে লেখা JavaScript-এর সঙ্গে তুলনা করতে
`go run ./bench/rsbench web` চালান। সর্বশেষ ফলাফল [মূল README-তে](../../README.md#benchmarks)।

কম্পাইলারের ধাপগুলোর সময় মাপতে এই কমান্ড চালান।

```sh
go test ./tests -run '^$' -bench 'BenchmarkCompilerStages' -benchmem -count=5
```

## উদাহরণ

[`rcat`](../../examples/rcat.rsc) হলো RuneScript-এ লেখা একটি কমান্ড-লাইন ইউটিলিটি। `runescript run examples/rcat.rsc file.txt` দিয়ে ফাইল কপি করুন। এটি বাইনারি ডেটা, স্ট্যান্ডার্ড ইনপুটের জন্য `-`, এবং `-u` ও `--` সমর্থন করে। [GNU cat-এর সঙ্গে বেঞ্চমার্ক](../../README.md#rcat-vs-gnu-cat)।

[`examples/`](../../examples/README.md)-এ প্রতিটি বৈশিষ্ট্যের প্রোগ্রাম আছে: মৌলিক
বিষয়, `std:string`, কলব্যাক ও ল্যাম্বডা, একটি মৌলিক সংখ্যা গণক, ৩২,৭৬৮ ঘরের একটি
[Brainfuck ইন্টারপ্রেটার](../../examples/brainfuck.rsc), এবং দুটি প্রোগ্রাম
যা কম্পাইলার ইচ্ছাকৃতভাবে প্রত্যাখ্যান করে। প্রতিটি উদাহরণের আউটপুট টেস্ট দিয়ে
যাচাই করা হয়।

### ওয়েব অ্যাপ তৈরি

[ওয়েব CLI গাইড](../../docs/guide/47-web-cli.md) অনুসরণ করে কাউন্টার তৈরি করুন।

```sh
runescript init web --template minimal counter
cd counter
runescript dev --devtools
```

ডেভ সার্ভার বন্ধ করে Chromium দিয়ে পরীক্ষা করুন, তারপর বিল্ড ও প্রিভিউ চালান।

```sh
runescript test --browser
runescript build --target web --analyze
runescript preview
```

### স্নেক খেলুন

রিপোজিটরির মূল ফোল্ডার থেকে ব্রাউজার সংস্করণ তৈরি করুন।

```sh
go run ./cmd/runescript build --target wasm -o snake-web examples/native/snake.rsc
python3 -m http.server --bind 127.0.0.1 --directory snake-web 8000
```

Linux x86-64-এ ডেস্কটপ সংস্করণ তৈরি ও চালাতে এই কমান্ডগুলো ব্যবহার করুন।

```sh
CGO_ENABLED=1 go build -tags runescript_gfx -o snake-linux-amd64 ./examples/native
./snake-linux-amd64
```

## ডকুমেন্টেশন

- [গাইড](docs/guide/README.md): উদাহরণসহ প্রতিটি বৈশিষ্ট্যের পরিচয় (সবগুলো টেস্টে কম্পাইল হয়)
- [স্ট্যান্ডার্ড লাইব্রেরি: std:string](docs/guide/10-std-string.md)
- [লেখা ও তালিকা: +, $"…", char, Array<T>](docs/guide/16-text-and-arrays.md)
- [টাইপযুক্ত null, নির্দিষ্ট টাইপ এবং জেনেরিক](docs/guide/17-typed-nulls.md)
- [সংখ্যার গভীরে: প্রস্থ, লিটারাল, বিট, std:math](docs/guide/18-numbers.md)
- [স্ট্রাক্ট](docs/guide/19-structs.md)
- [ফাইল, ইনপুট ও আউটপুট: std:io, std:process, std:fs, std:path](docs/guide/20-files-and-input.md)
- [JSON: std:json](docs/guide/21-json.md)
- [CSV, ম্যাট্রিক্স ও ভার্সন: std:csv, std:matrix, std:semver](docs/guide/22-csv-matrix-semver.md)
- [এডিটর: VS Code, Vim, Neovim, Emacs ও runescript lsp](docs/guide/23-editors.md)
- [JavaScript-এ কম্পাইল](docs/guide/11-javascript.md)
- [ডায়াগনস্টিক তালিকা](docs/guide/08-diagnostics.md)
- [ActionScript 3 থেকে আসছেন?](docs/guide/09-coming-from-actionscript.md)
- [রোডম্যাপ](../../docs/ROADMAP.md) (ইংরেজিতে)

### ডকুমেন্টেশন সাইট তৈরি

নতুন চেকআউট থেকে সাইট তৈরি করুন।

```sh
git clone https://github.com/AurielSolaris/runescript.git
cd runescript
go run ./cmd/runescript build --target web examples/static-docs
```

আবার বিল্ড করার আগে শুধু তৈরি করা আউটপুট ফোল্ডারটি মুছুন।

```sh
rm -rf -- examples/static-docs/dist
go run ./cmd/runescript build --target web examples/static-docs
go test ./internal/webbuild -run TestBuildStaticDocs
```

মূল ডকুমেন্টেশন সম্পাদনার পরে কপিগুলো হালনাগাদ ও যাচাই করুন।

```sh
node examples/static-docs/tooling/sync.mjs
node examples/static-docs/tooling/sync.mjs --check
```

## রিপোজিটরির গঠন

```text
cmd/runescript/        CLI commands and version reporting
cmd/runescript-wasm/   Run-only browser WebAssembly entry point
internal/
  srcenc/              Source encoding detection and UTF-8 conversion
  lexer/               Tokens and source positions
  parser/              RuneScript and template parser
  ast/                 Syntax tree
  loader/              Package and file imports
  checker/             Name resolution, static types, module metadata, warnings
  types/               Semantic types
  ir/                  Typed IR, lowering, verification, and shared traversal
  driver/              Source loading, checking, and Go VM execution
  runtime/             Go closure engine, register VM, and reference evaluator
  asmgen/              x86 and x86-64 NASM backends, native runtime, and linking
  jsbuild/             Source-to-JavaScript build orchestration
  jsgen/               JS emission, reachability, runtime linking, source maps, and CSS
  jshost/              Host-neutral JavaScript adapters
  webbuild/            Multi-page HTML and asset assembly
  wasmbuild/           Go and raylib WebAssembly bundle assembly
  dom/                 HTML and SVG metadata for template checks
  devserver/           Local HTTP server and browser live-reload client
  watch/               File polling for dev and run --watch
  lsp/                 Language server
  conv/                Checked conversions and number formatting
  fmath/               Floating-point math shared by the Go and JS targets
  diagnostics/         Error and warning codes, positions, and formatting
  term/                Terminal detection and color support
libc/                  Embedded memory, decimal and platform I/O helpers
stdlib/                Go-native standard library, graphics, and widgets
examples/              CLI programs, web templates, multi-page site, and games
editors/               VS Code, Vim and Neovim, and Emacs integrations
tests/                 End-to-end and documentation tests with testdata fixtures
bench/                 rsbench runner, TypeScript suite, profiling, and web benchmark
docs/                  Language guide and roadmap
localization/          Bengali and Hebrew README and guide translations
assets/                RuneScript SVGs and generated PNGs
scripts/               Logo rendering and translation status
install.sh, install.ps1  Per-user installers
```

## অনুবাদ

ইংরেজিই মূল: ইংরেজি README এবং [`docs/`](../../docs/) হলো চূড়ান্ত উৎস। অনুবাদগুলো
থাকে [`localization/`](../README.md)-এ, প্রতিটি ভাষার জন্য একটি ফোল্ডার:

| ভাষা | ফোল্ডার | যা অনূদিত |
|---|---|---|
| বাংলা | [`localization/bn/`](README.md) | README এবং গাইড |
| עברית (হিব্রু) | [`localization/heb/`](../heb/README.md) | README এবং গাইড |

বাংলা ও হিব্রু অনুবাদ AI-এর সাহায্যে রক্ষণাবেক্ষণ করা হয় এবং লেখক নিজে হাতে যাচাই
করেন। **সাহায্য সাদরে গ্রহণীয়:** মাতৃভাষী পাঠকদের সংশোধন এবং নতুন ভাষা, দুটোই
খুব কাম্য। অনুবাদ কীভাবে সাজানো ও ইংরেজি ডকুমেন্টের সঙ্গে হালনাগাদ রাখা হয়, তা
দেখুন [localization/README.md](../README.md)-এ (ইংরেজিতে)।

## লোগো

`assets/runescript.svg` (README-এর জন্য) এবং `assets/runescript-icon.svg` (ছোট
আইকনের জন্য) হাতে লেখা সোর্স ফাইল। PNG-গুলো এগুলো থেকেই তৈরি করা হয়:

```sh
scripts/render-logo.sh     # needs Microsoft Edge or Chrome; override with BROWSER=...
```

## লাইসেন্স

RuneScript [MIT লাইসেন্সের](../../LICENSE) অধীনে প্রকাশিত।

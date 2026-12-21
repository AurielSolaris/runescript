<!-- source: docs/guide/09-coming-from-actionscript.md @ 362a461 -->

> এটি [ইংরেজি মূল লেখার](../../../../docs/guide/09-coming-from-actionscript.md) অনুবাদ। পার্থক্য থাকলে ইংরেজি সংস্করণটিই সঠিক। অনুবাদটি AI-এর সাহায্যে করা এবং লেখক যাচাই করেছেন।

# ৯. ActionScript 3 থেকে আসছেন?

RuneScript ActionScript 3 থেকে *অনুপ্রাণিত*, কিন্তু এর সঙ্গে সামঞ্জস্যপূর্ণ নয়।
AS3 কোড না বদলে কম্পাইল হবে না। মূল পার্থক্যগুলো:

## ঘোষণা: আগে টাইপ, `function` নেই, `var` নেই

ActionScript 3:

```as3
package {
    public class Greeter {
        public function sayHi(message:String, times:int):void {
            for (var i:int = 0; i < times; i++) {
                trace(message);
            }
        }
    }
}
```

RuneScript-এ একই কাজ একটি টপ-লেভেল ফাংশন দিয়ে:

```actionscript
package main;

public void sayHi(string message, int times) {
    for (int i = 0; i < times; i++) {
        trace(message);
    }
}

protected int main() {
    sayHi("hi", 2);
    return 0;
}
```

| AS3 | RuneScript |
|---|---|
| `package x { … }` | `package x;` |
| `function f(a:int):int` | `int f(int a)` |
| `var n:int = 0;` | `int n = 0;` |
| `String`, `Boolean` | `string`, `bool` |
| সেমিকোলন ঐচ্ছিক | সেমিকোলন বাধ্যতামূলক |
| `*` / টাইপ বাদ দেওয়া চলে | প্রতিটি ভেরিয়েবল, প্যারামিটার ও ফাংশনের টাইপ স্পষ্ট করে লেখা; কোনো `any` নেই |
| `Array`, `Vector.<String>` | `Array<string>`: প্রতিটি এলিমেন্টের টাইপ ঘোষিত টাইপই |
| `"n=" + 5` | `"n=" + (string) 5` অথবা `$"n={5}"`: `+` কখনো সংখ্যা রূপান্তর করে না |
| `null`, `*` | অনুপস্থিত মানের জন্য `Type.null` এবং পরীক্ষার জন্য `value.isNull` ব্যবহার করুন |

## আরও কঠোর পূর্ণসংখ্যা

| কোড | AS3 | RuneScript |
|---|---|---|
| `var u:uint = -1;` | হয়ে যায় 4294967295 | কম্পাইল এরর `ASX-TYPE-007` |
| `uint` ← `int` ভেরিয়েবল | নিঃশব্দে রূপান্তরিত হয় | কম্পাইল এরর `ASX-TYPE-004` |
| `int + uint` | নিঃশব্দে রূপান্তরিত হয় | কম্পাইল এরর `ASX-TYPE-011` |
| `int.MAX_VALUE + 1` | ঘুরে একটি ঋণাত্মক সংখ্যা হয়ে যায় | কখনো নিঃশব্দে ঘোরে না (v0.1: রানটাইম এরর `ASX-RUN-002`) |
| `7 / 2` | `3.5` (একটি `Number`) | `3` (পূর্ণসংখ্যার ভাগ) |

## আরও কঠোর শর্ত

AS3-তে `if (count)` বা `if (name)` লেখা যায়। RuneScript-এ একটি `bool` লাগে, তাই
লিখুন `if (count != 0)`।

## ক্লোজার

AS3-এর ক্লোজার বাইরের ফাংশনের ভেরিয়েবল ধরে রাখে (capture করে)। RuneScript-এর
ফাংশন তা করে না: নেস্টেড ফাংশন ও ল্যাম্বডা কেবল নিজেদের প্যারামিটার ও লোকাল
ভেরিয়েবল, আর অন্যান্য ফাংশন ব্যবহার করতে পারে। তার বদলে মানগুলো প্যারামিটার হিসেবে
পাঠান।

| AS3 | RuneScript |
|---|---|
| `function(a:int):int { return a * 2; }` | `(int a) => a * 2` |
| `var f:Function = add;` | `int(int, int) f = add;` (টাইপসহ) |
| `public function f():void` | `public void f()` (অ্যাক্সেস মডিফায়ার বাধ্যতামূলক) |

## ব্লক স্কোপ

AS3-তে লুপের ভেতরে ঘোষিত `var` পুরো ফাংশনে দেখা যায়। RuneScript-এ একটি ভেরিয়েবল
কেবল তার ব্লকেই থাকে। নেস্টেড ব্লকের একটি ভেরিয়েবল বাইরের ব্লকের কোনো ভেরিয়েবলকে
আড়াল করতে পারে, একটি সতর্কবার্তাসহ, কিন্তু একই ব্লকের কোনোটিকে নয়।
`int n;` ও `string s;` যথাক্রমে `int.null` ও `string.null` দিয়ে শুরু হয়।

## প্রবেশবিন্দু

AS3 প্রোগ্রাম শুরু হয় একটি ডকুমেন্ট ক্লাস থেকে। RuneScript প্রোগ্রাম শুরু হয়
একটি টপ-লেভেল `protected int main()` ফাংশন থেকে, কোনো ক্লাস লাগে না।

## AS3-এর মতোই

- `trace(a, b, c)` তার আর্গুমেন্টগুলো স্পেস দিয়ে আলাদা করে দেখায়।
- `public`, `protected` ও `private` দিয়ে দৃশ্যমানতা নিয়ন্ত্রণ করা হয়। `protected` প্যাকেজে ও `private` ফাইলে সীমিত।
- `int` ও `uint` পরিচিত পূর্ণসংখ্যার নাম, এবং `int` ডিফল্টভাবে 32-বিট।
- C-ধাঁচের `if`, `while`, `for`, `break`, `continue`, `&&`, `||` ও `!`।

## ক্লাস ও গ্রাফিক্স

একক ইনহেরিট্যান্স, নির্দিষ্ট ইন্টারফেস ও `static` সদস্য সমর্থিত। AS3 অ্যানোটেশন ও E4X XML সিনট্যাক্স সমর্থিত নয়। [ক্লাসের গাইড](../../../../docs/guide/24-classes.md)

[রোডম্যাপ](../../../../docs/ROADMAP.md)

ডেস্কটপ গেমের জন্য `rune.gfx` ও `rune.gui` ব্যবহার করুন। একই গেম
ব্রাউজারে চালাতে `--target wasm` দিয়ে বিল্ড করুন।
[গ্রাফিক্স গাইড (ইংরেজিতে)](../../../../docs/guide/25-native-graphics.md)

পরবর্তী: [স্ট্যান্ডার্ড লাইব্রেরি: `std:string`](10-std-string.md)

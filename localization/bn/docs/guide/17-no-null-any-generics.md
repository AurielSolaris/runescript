<!-- source: docs/guide/17-no-null-any-generics.md @ 362a461 -->

> এটি [ইংরেজি মূলের](../../../../docs/guide/17-no-null-any-generics.md) অনুবাদ। কোনো পার্থক্য থাকলে ইংরেজি সংস্করণ প্রাধান্য পাবে।

# ১৭. টাইপযুক্ত null, নির্দিষ্ট টাইপ এবং জেনেরিক

প্রতিটি মানের টাইপের নিজস্ব null মান আছে। অনুপস্থিতি বোঝাতে `int.null`,
`string.null` বা `Array<int>.null` লিখুন। মান পরীক্ষার জন্য শুধু পড়া যায়
এমন বুলিয়ান প্রপার্টি `value.isNull` ব্যবহার করুন। `int n;` দিয়ে ঘোষিত
ভেরিয়েবল `int.null` থেকে শুরু হয়। শূন্য, false, খালি স্ট্রিং এবং খালি
অ্যারে সবই উপস্থিত মান।

```actionscript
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

পুরোনো কোড হালনাগাদ করার সময় কাউন্টার ও অ্যারের প্রাথমিক মান স্পষ্টভাবে
লিখুন। শূন্য বা খালি অ্যারে দিয়ে শুরু করতে `int count = 0;` এবং
`Array<int> items = [];` ব্যবহার করুন।

খুঁজে কিছু না পেলে ফাংশন টাইপযুক্ত null ফেরত দিতে পারে। এখানে প্রথম
মিলের ইনডেক্স শূন্য, যা একটি উপস্থিত ফলাফল।

```actionscript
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

গাণিতিক অপারেশন, ইনডেক্স ব্যবহার বা ফাংশন কলের মতো কাজে নির্দিষ্ট মান
প্রয়োজন। সেখানে null দিলে ধরা যায় এমন `TypeError` (`ASX-RUN-013`) হয়।
মান অ্যাসাইন, RuneScript ফাংশনে পাঠানো বা ফেরত দেওয়ার সময় null এবং
ঘোষিত টাইপ বজায় থাকে। `==`-এর মতো অপারেটরের টাইপের নিয়ম একই থাকে।

RuneScript-এ প্রতিটি ভেরিয়েবল, প্যারামিটার ও ফলাফলের নির্দিষ্ট টাইপ থাকে।
একা `null` একটি অসংজ্ঞায়িত নাম এবং `any` একটি অজানা টাইপ। প্রয়োজনীয়
টাইপের জন্য ফাংশন লিখুন। বিল্ট-ইন `Array<T>` ও `Signal<T>` টাইপ আর্গুমেন্ট নেয়।

পরবর্তী: [সংখ্যা সম্পর্কে বিস্তারিত](18-numbers.md)

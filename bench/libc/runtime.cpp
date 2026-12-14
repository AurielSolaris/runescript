#include <algorithm>
#include <bit>
#include <charconv>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <cmath>
#include <new>
#include <random>

using namespace std;
extern "C" {
void *rs_alloc(size_t), *rust_alloc(size_t);
void rs_release(void *, size_t), rust_release(void *, size_t);
size_t rs_integer(char *, int64_t), rust_integer(char *, int64_t);
size_t rs_float(char *, double), rust_float(char *, double);
double rs_parse(const char *, size_t), rust_parse(const char *, size_t);
}

static void *cpp_alloc(size_t n) { return ::operator new(n); }
static void cpp_release(void *p, size_t) { ::operator delete(p); }
static size_t cpp_integer(char *p, int64_t n) { return to_chars(p, p + 32, n).ptr - p; }
static size_t cpp_float(char *p, double n) { return to_chars(p, p + 32, n).ptr - p; }
static double cpp_parse(const char *s, size_t n) {
    double result;
    auto r = from_chars(s, s + n, result);
    if (r.ec != errc{} || r.ptr != s + n) abort();
    return result;
}

struct Impl {
    decltype(&cpp_alloc) allocate;
    decltype(&cpp_release) release;
    decltype(&cpp_integer) integer;
    decltype(&cpp_float) format;
    decltype(&cpp_parse) parse;
};
static Impl impls[] = {{rs_alloc, rs_release, rs_integer, rs_float, rs_parse},
                       {cpp_alloc, cpp_release, cpp_integer, cpp_float, cpp_parse},
                       {rust_alloc, rust_release, rust_integer, rust_float, rust_parse}};
constexpr unsigned input_count = 1024, rounds = 9, repeats = 128;
struct Input {
    int64_t integer;
    double number;
    size_t size, length;
    char text[32];
};
static Input inputs[input_count];
static volatile uint64_t sink;

static void prepare(bool full) {
    mt19937_64 random(42);
    for (auto &v : inputs) {
        v.integer = bit_cast<int64_t>(random());
        v.number = (int64_t(random() % 2000000001) - 1000000000) / 1000.0;
        if (full) {
            int exponent = int(random() % 55) - 4;
            double mantissa = double(bit_cast<int64_t>(random())) / 9223372036854775808.0;
            v.number = ldexp(mantissa, exponent);
        }
        v.size = 16 + random() % 497;
        v.length = cpp_float(v.text, v.number);
        for (const auto &impl : impls) {
            char out[32], expected[32];
            size_t n = impl.integer(out, v.integer);
            if (n != cpp_integer(expected, v.integer) || memcmp(out, expected, n)) abort();
            n = impl.format(out, v.number);
            if (n > 32 || cpp_parse(out, n) != v.number || impl.parse(v.text, v.length) != v.number)
                abort();
        }
    }
}

// Exercise the exact fallback as well as short, ordinary decimal inputs.
// Only parsing is compared because the languages choose different notation.
static void prepare_exponents() {
    mt19937_64 random(43);
    for (auto &v : inputs) {
        do {
            v.number = bit_cast<double>(random());
        } while (!isfinite(v.number));
        auto result = to_chars(v.text, v.text + sizeof(v.text), v.number, chars_format::scientific);
        if (result.ec != errc{}) abort();
        v.length = result.ptr - v.text;
        for (const auto &impl : impls)
            if (bit_cast<uint64_t>(impl.parse(v.text, v.length)) != bit_cast<uint64_t>(v.number))
                abort();
    }
}

static double sample(const Impl &impl, int op) {
    char out[32];
    uint64_t check = 0;
    auto start = chrono::steady_clock::now();
    for (unsigned r = 0; r < repeats; r++) {
        if (!op) {
            void *batch[128];
            for (unsigned base = 0; base < input_count; base += 128) {
                for (unsigned i = 0; i < 128; i++) {
                    auto p = static_cast<unsigned char *>(impl.allocate(inputs[base + i].size));
                    if (!p) abort();
                    *p = (unsigned char)i;
                    batch[i] = p;
                }
                for (unsigned i = 0; i < 128; i++) {
                    check += *static_cast<unsigned char *>(batch[i]);
                    impl.release(batch[i], inputs[base + i].size);
                }
            }
        } else {
            for (const auto &v : inputs) {
                if (op == 1) {
                    check += impl.integer(out, v.integer);
                    check += out[0];
                }
                if (op == 2) {
                    check += impl.format(out, v.number);
                    check += out[0];
                }
                if (op == 3) check += bit_cast<uint64_t>(impl.parse(v.text, v.length));
            }
        }
    }
    sink = check;
    return chrono::duration<double, nano>(chrono::steady_clock::now() - start).count() /
           (input_count * repeats);
}

int main() {
    prepare(false);
    puts("ns/op,rune,cpp,rust");
    int op = 0;
    for (auto name : {"alloc+free", "int64 format", "short float64 format", "short float64 parse",
                      "mixed float64 format", "mixed float64 parse", "full-range parse"}) {
        if (op == 4) prepare(true);
        if (op == 6) prepare_exponents();
        double values[3][rounds];
        for (int r = -1; r < int(rounds); r++) {
            for (int j = 0; j < 3; j++) {
                int lane = (r + j + 1) % 3;
                double ns = sample(impls[lane], op >= 5 ? 3 : op == 4 ? 2 : op);
                if (r >= 0) values[lane][r] = ns;
            }
        }
        printf("%s", name);
        for (auto &v : values) {
            sort(begin(v), end(v));
            printf(",%.2f", v[rounds / 2]);
        }
        puts("");
        op++;
    }
}

package bench;

use "std:process";
use "std:time";
use "std:string";

// The reference dataset contains ASCII strings.
private Array<string> characters(string s) {
    Array<string> chars = [];
    for (int i = 0; i < string.len(s); i++) {
        chars.push(string.slice(s, i, i + 1));
    }
    return chars;
}

private int distance(string a, string b) {
    if (a == b) { return 0; }
    if (string.len(a) > string.len(b)) { return distance(b, a); }
    Array<string> x = characters(a);
    int m = x.length;
    Array<int> prev = [];
    Array<int> curr = [];
    for (int i = 0; i <= m; i++) {
        prev.push(i);
        curr.push(0);
    }
    for (int j = 1; j <= string.len(b); j++) {
        string ch = string.slice(b, j - 1, j);
        curr[0] = j;
        for (int i = 1; i <= m; i++) {
            int best = prev[i - 1];
            if (x[i - 1] != ch) { best++; }
            if (prev[i] + 1 < best) { best = prev[i] + 1; }
            if (curr[i - 1] + 1 < best) { best = curr[i - 1] + 1; }
            curr[i] = best;
        }
        Array<int> swap = curr;
        curr = prev;
        prev = swap;
    }
    return prev[m];
}

private Array<int> distances(Array<string> words) {
    Array<int> result = [];
    for (int i = 0; i < words.length; i++) {
        for (int j = i + 1; j < words.length; j++) {
            result.push(distance(words[i], words[j]));
        }
    }
    return result;
}

protected int main() {
    Array<string> words = process.args();
    Array<int> result = distances(words);
    int64 start = time.nowNanoSec();
    result = distances(words);
    int64 elapsed = time.nowNanoSec() - start;
    int sum = 0;
    for each (int d in result) { sum += d; }
    trace(elapsed, result.length, sum);
    return 0;
}

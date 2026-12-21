package rdiff;

use "./cli.rsc";
use "std:process";

private struct Line {
    string text;
    bool terminated;
}

private struct Match {
    int left;
    int right;
}

private Array<Line> readLines(string name) {
    Array<Line> result = [];
    cli.Input input = new cli.Input(name);
    try {
        while (true) {
            Array<uint8> record = input.record(10);
            if (record.length == 0) { break; }
            result.push(Line{text: cli.recordText(record), terminated: record[record.length - 1] == 10});
        }
    } finally {
        input.close();
    }
    return result;
}

// Compute a row of LCS lengths in linear space. Reverse the ranges for the
// suffix row so a split can join the optimal prefix and suffix.
private Array<int> lcsRow(Array<Line> left, int begin, int end, Array<Line> right, int first, int last, bool reverse) {
    int width = last - first;
    Array<int> row = [];
    for (int j = 0; j <= width; j++) { row.push(0); }
    for (int i = 0; i < end - begin; i++) {
        int ai = begin + i;
        if (reverse) { ai = end - i - 1; }
        int diagonal = 0;
        for (int j = 1; j <= width; j++) {
            int bj = first + j - 1;
            if (reverse) { bj = last - j; }
            int above = row[j];
            if (left[ai] == right[bj]) { row[j] = diagonal + 1; }
            else if (row[j - 1] > above) { row[j] = row[j - 1]; }
            diagonal = above;
        }
    }
    return row;
}

private void align(Array<Line> left, int begin, int end, Array<Line> right, int first, int last, Array<Match> result) {
    int row = begin;
    int column = first;
    while (row < end && column < last && left[row] == right[column]) {
        result.push(Match{left: row, right: column});
        row++;
        column++;
    }
    int bottom = end;
    int far = last;
    while (bottom > row && far > column && left[bottom - 1] == right[far - 1]) {
        bottom--;
        far--;
    }
    if (bottom - row == 1) {
        for (int j = column; j < far; j++) {
            if (left[row] == right[j]) {
                result.push(Match{left: row, right: j});
                break;
            }
        }
    } else if (bottom > row && far > column) {
        int middle = row + (bottom - row) / 2;
        Array<int> before = lcsRow(left, row, middle, right, column, far, false);
        Array<int> after = lcsRow(left, middle, bottom, right, column, far, true);
        int width = far - column;
        int best = -1;
        int split = column;
        for (int j = 0; j <= width; j++) {
            int score = before[j] + after[width - j];
            if (score > best) { best = score; split = column + j; }
        }
        align(left, row, middle, right, column, split, result);
        align(left, middle, bottom, right, split, far, result);
    }
    for (int i = 0; i < end - bottom; i++) {
        result.push(Match{left: bottom + i, right: far + i});
    }
}

private void showLine(string prefix, Line line) {
    trace(prefix + line.text);
    if (!line.terminated) { trace("\\ No newline at end of file"); }
}

private string span(int first, int end) {
    if (first + 1 == end) { return (string) end; }
    return (string) (first + 1) + "," + (string) end;
}

private void normalHunk(Array<Line> left, int a, int endA, Array<Line> right, int b, int endB) {
    if (a == endA) {
        trace((string) a + "a" + span(b, endB));
    } else if (b == endB) {
        trace(span(a, endA) + "d" + (string) b);
    } else {
        trace(span(a, endA) + "c" + span(b, endB));
    }
    for (int i = a; i < endA; i++) { showLine("< ", left[i]); }
    if (a != endA && b != endB) { trace("---"); }
    for (int j = b; j < endB; j++) { showLine("> ", right[j]); }
}

private string unifiedRange(int length) {
    if (length == 0) { return "0,0"; }
    if (length == 1) { return "1"; }
    return "1," + (string) length;
}

private int diff(Array<string> args) {
    cli.Options options = cli.options(args, "uq");
    cli.count(options.operands, 2, 2);
    string first = options.operands[0];
    string second = options.operands[1];
    if (first == "-" && second == "-") { return 0; }
    Array<Line> left = readLines(first);
    Array<Line> right = readLines(second);
    if (left.length == right.length) {
        bool equal = true;
        for (int i = 0; i < left.length; i++) {
            if (left[i] != right[i]) { equal = false; break; }
        }
        if (equal) { return 0; }
    }
    if (options.has("q")) {
        trace("Files " + first + " and " + second + " differ");
        return 1;
    }
    Array<Match> matches = [];
    align(left, 0, left.length, right, 0, right.length, matches);
    matches.push(Match{left: left.length, right: right.length});
    bool unified = options.has("u");
    if (unified) {
        trace("--- " + first);
        trace("+++ " + second);
        trace("@@ -" + unifiedRange(left.length) + " +" + unifiedRange(right.length) + " @@");
    }
    int a = 0;
    int b = 0;
    for (int i = 0; i < matches.length; i++) {
        Match nextLine = matches[i];
        if (unified) {
            for (int j = a; j < nextLine.left; j++) { showLine("-", left[j]); }
            for (int j = b; j < nextLine.right; j++) { showLine("+", right[j]); }
            if (nextLine.left < left.length) { showLine(" ", left[nextLine.left]); }
        } else if (a != nextLine.left || b != nextLine.right) {
            normalHunk(left, a, nextLine.left, right, b, nextLine.right);
        }
        a = nextLine.left + 1;
        b = nextLine.right + 1;
    }
    return 1;
}

protected int main() {
    Array<string> args = process.args();
    if (args.length == 1 && args[0] == "--help") { trace("usage: r-diff [-uq] FILE FILE"); return 0; }
    try {
        return diff(args);
    } catch (Error err) {
        cli.report("r-diff", err);
        return 2;
    }
}

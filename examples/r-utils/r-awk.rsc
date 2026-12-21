package rawk;

use "./cli.rsc";
use "rune.unix";
use "std:string";

private struct Expression {
    string kind;
    string literal;
    int field;
}

private class Rule {
    public string phase = "record";
    public unix.Regex pattern;
    public Array<Expression> expressions = [];

    public Rule(string source) {
        string script = string.trimSpace(source);
        int open = string.index(script, "{");
        if (open < 0 && string.hasPrefix(script, "/") && string.hasSuffix(script, "/")) {
            this.pattern = unix.compile(string.slice(script, 1, string.len(script) - 1));
            this.expressions.push(Expression{kind: "record", literal: "", field: 0});
            return;
        }
        if (open < 0 || !string.hasSuffix(script, "}")) {
            throw new ArgumentError("expected one print rule");
        }
        string guard = string.trimSpace(string.slice(script, 0, open));
        if (guard == "BEGIN" || guard == "END") { this.phase = guard; }
        else if (string.hasPrefix(guard, "/") && string.hasSuffix(guard, "/") && string.len(guard) > 1) {
            this.pattern = unix.compile(string.slice(guard, 1, string.len(guard) - 1));
        } else if (guard != "") { throw new ArgumentError("unsupported pattern " + guard); }
        string body = string.trimSpace(string.slice(script, open + 1, string.len(script) - 1));
        body = string.trimSpace(string.trimSuffix(body, ";"));
        if (body == "print") {
            this.expressions.push(Expression{kind: "record", literal: "", field: 0});
            return;
        }
        if (!string.hasPrefix(body, "print ") && !string.hasPrefix(body, "print\t")) {
            throw new ArgumentError("only print actions are supported");
        }
        Array<uint8> bytes = string.bytes(string.slice(body, 6, string.len(body)));
        bool quoted = false;
        bool escaped = false;
        int start = 0;
        for (int i = 0; i < bytes.length; i++) {
            if (escaped) { escaped = false; }
            else if (bytes[i] == 92 && quoted) { escaped = true; }
            else if (bytes[i] == 34) { quoted = !quoted; }
            else if (bytes[i] == 44 && !quoted) {
                this.addExpression(string.fromBytes(bytes.slice(start, i)));
                start = i + 1;
            }
        }
        if (quoted) { throw new ArgumentError("unterminated string literal"); }
        this.addExpression(string.fromBytes(bytes.slice(start, bytes.length)));
    }

    private void addExpression(string input) {
        string token = string.trimSpace(input);
        if (token == "NR" || token == "FNR" || token == "NF") {
            this.expressions.push(Expression{kind: token, literal: "", field: 0});
        } else if (token == "$0") {
            this.expressions.push(Expression{kind: "record", literal: "", field: 0});
        } else if (string.hasPrefix(token, "$")) {
            int field = cli.positive(string.trimPrefix(token, "$"));
            this.expressions.push(Expression{kind: "field", literal: "", field: field});
        } else if (string.hasPrefix(token, "\"") && string.hasSuffix(token, "\"") && string.len(token) > 1) {
            string value = string.slice(token, 1, string.len(token) - 1);
            value = string.replaceAll(value, "\\n", "\n");
            value = string.replaceAll(value, "\\t", "\t");
            value = string.replaceAll(value, "\\\"", "\"");
            this.expressions.push(Expression{kind: "literal", literal: value, field: 0});
        } else {
            throw new ArgumentError("unsupported print expression " + token);
        }
    }

    public void emit(string text, Array<string> fields, int64 records, int64 fileRecords) {
        if (!this.pattern.isNull && !unix.matches(this.pattern, text)) { return; }
        Array<string> output = [];
        for (int i = 0; i < this.expressions.length; i++) {
            Expression item = this.expressions[i];
            if (item.kind == "record") { output.push(text); }
            else if (item.kind == "NF") { output.push((string) fields.length); }
            else if (item.kind == "NR") { output.push((string) records); }
            else if (item.kind == "FNR") { output.push((string) fileRecords); }
            else if (item.kind == "literal") { output.push(item.literal); }
            else if (item.field <= fields.length) { output.push(fields[item.field - 1]); }
            else { output.push(""); }
        }
        trace(string.join(output, " "));
    }
}

private int awk(Array<string> args) {
    int at = 0;
    string separator = " ";
    if (args.length > 0 && string.hasPrefix(args[0], "-F")) {
        separator = string.trimPrefix(args[0], "-F");
        at++;
        if (separator == "") {
            if (at == args.length) { throw new ArgumentError("missing separator for -F"); }
            separator = args[at];
            at++;
        }
    }
    if (at < args.length && args[at] == "--") { at++; }
    if (at == args.length) { throw new ArgumentError("missing program"); }
    Rule rule = new Rule(args[at]);
    if (rule.phase == "BEGIN") { rule.emit("", [], 0, 0); return 0; }
    Array<string> files = cli.defaults(args.slice(at + 1, args.length), "-");
    int64 records = 0;
    int64 fileRecords = 0;
    Array<string> fields = [];
    string last = "";
    for (int i = 0; i < files.length; i++) {
        cli.Input source = new cli.Input(files[i]);
        fileRecords = 0;
        try {
            while (true) {
                Array<uint8> record = source.record(10);
                if (record.length == 0) { break; }
                last = cli.recordText(record);
                records++;
                fileRecords++;
                if (separator == " ") { fields = string.fields(last); }
                else { fields = string.split(last, separator); }
                if (rule.phase == "record") { rule.emit(last, fields, records, fileRecords); }
            }
        } finally {
            source.close();
        }
    }
    if (rule.phase == "END") { rule.emit(last, fields, records, fileRecords); }
    return 0;
}

protected int main() {
    return cli.run("r-awk", "[-F SEPARATOR] '[/PATTERN/] {print EXPRESSION, ...}' [FILE ...]", awk);
}

"""Run the pinned reference implementations and verify every checksum."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile

ref = Path(sys.argv[1]).resolve()
data = ref / "levenshtein-words.txt"
samples = {}
with tempfile.TemporaryDirectory() as work:
    # The upstream JS and PHP drivers still use the old ordered-pair protocol.
    js = Path(work, "run.cjs")
    js.write_text((ref / "js/code.js").read_text().split("/**\n* Main function")[0] + """
function distances(words) {
    const values = [];
    for (let i = 0; i < words.length; i++)
        for (let j = i + 1; j < words.length; j++)
            values.push(levenshteinDistance(words[i], words[j]));
    return values;
}
const words = require("fs").readFileSync(process.argv[2], "utf8").trimEnd().split(/\\r?\\n/);
distances(words);
const start = performance.now();
const values = distances(words);
const ms = performance.now() - start;
console.log([ms,0,ms,ms,1,values.reduce((a,b) => a+b,0)].join(","));
""")
    php = Path(work, "run.php")
    php.write_text((ref / "php/code.php").read_text().split("// Main function")[0] + """
function distances($words) {
    $values = [];
    $n = count($words);
    for ($i = 0; $i < $n; $i++)
        for ($j = $i+1; $j < $n; $j++)
            $values[] = levenshtein_distance($words[$i], $words[$j]);
    return $values;
}
$words = file($argv[1], FILE_IGNORE_NEW_LINES);
distances($words);
$start = hrtime(true);
$values = distances($words);
$ms = (hrtime(true)-$start)/1e6;
echo implode(",", [$ms,0,$ms,$ms,1,array_sum($values)]);
""")
    for name, command in {
        "C": ["c/run", "1", "1"],
        "C++": ["cpp/run", "1", "1"],
        "Java": ["java", "-cp", ".:../lib/java", "jvm.run", "1", "1"],
        "JavaScript · Bun": ["bun", js],
        "JavaScript · Node": ["node", js],
        "PHP": ["php", php],
        "Python": ["python3", "py/run.py", "1", "1"],
    }.items():
        row = subprocess.check_output(command + [data], cwd=ref, text=True).strip().split(",")
        if row[4:] != ["1", "554324"]:
            raise ValueError((name, row))
        samples[name] = [float(row[0])]
        print(name, row[0], flush=True)
Path("comparisons-x86.json" if "--x86" in sys.argv else "comparisons.json").write_text(json.dumps(samples, indent=2) + "\n")

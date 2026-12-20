package main;

use "std:string";

public class Solution {
    public string AddBinary(string a, string b) {
        Array<string> aDigits = string.split(a, "");
        Array<string> bDigits = string.split(b, "");
        Array<string> result = [];
        int carry = 0;
        int i = aDigits.length - 1;
        int j = bDigits.length - 1;

        while (i >= 0 || j >= 0 || carry > 0) {
            int total = carry;
            if (i >= 0) {
                total += (int) (char) aDigits[i] - (int) '0';
                i--;
            }
            if (j >= 0) {
                total += (int) (char) bDigits[j] - (int) '0';
                j--;
            }

            result.push((string) (total % 2));
            carry = total / 2;
        }

        result.reverse();
        return string.join(result, "");
    }
}

protected int main() {
    Solution solution = new Solution();
    trace(solution.AddBinary("11", "1"));
    trace(solution.AddBinary("1010", "1011"));
    trace(solution.AddBinary("0", "0"));
    return 0;
}

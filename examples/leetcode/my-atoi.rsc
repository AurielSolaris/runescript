package main;

use "std:string";

public class Solution {
    public int myAtoi(string s) {
        Array<string> chars = string.split(s, "");
        int i = 0;
        int n = chars.length;
        while (i < n && chars[i] == " ") {
            i++;
        }

        int sign = 1;
        if (i < n && (chars[i] == "-" || chars[i] == "+")) {
            if (chars[i] == "-") {
                sign = -1;
            }
            i++;
        }

        int64 limit = 2147483647;
        if (sign < 0) {
            limit = 2147483648;
        }
        int64 result = 0;
        while (i < n) {
            char c = (char) chars[i];
            if (c < '0' || c > '9') {
                break;
            }

            int64 digit = (int64) ((int) c - (int) '0');
            if (result > (limit - digit) / 10) {
                if (sign < 0) {
                    return -2147483648;
                }
                return 2147483647;
            }
            result = result * 10 + digit;
            i++;
        }

        if (sign < 0) {
            return (int) -result;
        }
        return (int) result;
    }
}

protected int main() {
    Solution solution = new Solution();
    trace(solution.myAtoi("42"));
    trace(solution.myAtoi("   -42"));
    trace(solution.myAtoi("4193 with words"));
    trace(solution.myAtoi("words and 987"));
    trace(solution.myAtoi("-91283472332"));
    trace(solution.myAtoi("91283472332"));
    return 0;
}

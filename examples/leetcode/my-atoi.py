class Solution:
    def myAtoi(self, s: str) -> int:
        int_max = 2**31 - 1
        int_min = -(2**31)

        i = 0
        n = len(s)
        while i < n and s[i] == " ":
            i += 1

        sign = 1
        if i < n and s[i] in ("-", "+"):
            if s[i] == "-":
                sign = -1
            i += 1

        result = 0
        while i < n and "0" <= s[i] <= "9":
            result = result * 10 + int(s[i])
            i += 1

        result *= sign
        if result < int_min:
            return int_min
        if result > int_max:
            return int_max
        return result


if __name__ == "__main__":
    solution = Solution()
    for text in ("42", "   -42", "4193 with words", "words and 987", "-91283472332", "91283472332"):
        print(solution.myAtoi(text))

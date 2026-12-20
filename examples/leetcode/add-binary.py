class Solution:
    def AddBinary(self, a: str, b: str) -> str:
        result = []
        carry = 0
        i = len(a) - 1
        j = len(b) - 1

        while i >= 0 or j >= 0 or carry > 0:
            total = carry
            if i >= 0:
                total += int(a[i])
                i -= 1
            if j >= 0:
                total += int(b[j])
                j -= 1

            result.append(str(total % 2))
            carry = total // 2

        result.reverse()
        return "".join(result)


if __name__ == "__main__":
    solution = Solution()
    print(solution.AddBinary("11", "1"))
    print(solution.AddBinary("1010", "1011"))
    print(solution.AddBinary("0", "0"))

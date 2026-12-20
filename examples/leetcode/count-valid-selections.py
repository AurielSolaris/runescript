class Solution:
    def countValidSelections(self, nums: list[int]) -> int:
        n = len(nums)
        count = 0
        total = sum(nums)

        left_sum = 0
        for i in range(n):
            if nums[i] == 0:
                right_sum = total - left_sum
                diff = abs(left_sum - right_sum)

                if diff == 0:
                    count += 2
                elif diff == 1:
                    count += 1
            else:
                left_sum += nums[i]

        return count


if __name__ == "__main__":
    solution = Solution()
    print(solution.countValidSelections([1, 0, 2, 0, 3]))
    print(solution.countValidSelections([0]))
    print(solution.countValidSelections([1, 2, 3]))

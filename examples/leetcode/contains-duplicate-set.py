class Solution:
    def containsDuplicate(self, nums: list[int]) -> bool:
        seen = set()
        for n in nums:
            if n in seen:
                return True
            seen.add(n)
        return False

if __name__ == "__main__":
    solution = Solution()
    nums = [1, 2, 3, 4, 5]
    print(solution.containsDuplicate(nums))  # Output: False

    nums = [1, 2, 3, 4, 1]
    print(solution.containsDuplicate(nums))  # Output: True
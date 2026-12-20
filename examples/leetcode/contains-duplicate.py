class Solution:
    def containsDuplicate(self, nums: list[int]) -> bool:
        for i in range(len(nums)):
            for j in range(i + 1, len(nums)):
                if nums[i] == nums[j]:
                    return True
        return False

if __name__ == "__main__":
    solution = Solution()
    nums = [1, 2, 3, 4, 5]
    print(solution.containsDuplicate(nums))  # Output: False

    nums = [1, 2, 3, 4, 1]
    print(solution.containsDuplicate(nums))  # Output: True
package main;

public class Solution {
    public bool containsDuplicate(Array<int> nums) {
        for (int i = 0; i < nums.length; i++) {
            for (int j = i + 1; j < nums.length; j++) {
                if (nums[i] == nums[j]) {
                    return true;
                }
            }
        }
        return false;
    }
}

protected int main() {
    Solution solution = new Solution();
    Array<int> nums = [1, 2, 3, 4, 5];
    trace(solution.containsDuplicate(nums));

    nums = [1, 2, 3, 4, 1];
    trace(solution.containsDuplicate(nums));
    return 0;
}

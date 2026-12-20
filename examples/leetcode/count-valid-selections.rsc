package main;

use "std:math";

public class Solution {
    public int countValidSelections(Array<int> nums) {
        int n = nums.length;
        int count = 0;
        int total = 0;
        for each (int num in nums) {
            total += num;
        }

        int leftSum = 0;
        for (int i = 0; i < n; i++) {
            if (nums[i] == 0) {
                int rightSum = total - leftSum;
                int diff = math.abs(leftSum - rightSum);

                if (diff == 0) {
                    count += 2;
                } else if (diff == 1) {
                    count += 1;
                }
            } else {
                leftSum += nums[i];
            }
        }

        return count;
    }
}

protected int main() {
    Solution solution = new Solution();
    trace(solution.countValidSelections([1, 0, 2, 0, 3]));
    trace(solution.countValidSelections([0]));
    trace(solution.countValidSelections([1, 2, 3]));
    return 0;
}

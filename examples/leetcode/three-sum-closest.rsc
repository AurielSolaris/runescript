package main;

use "std:math";

public class Solution {
    public int ThreeSumClosest(Array<int> nums, int target) {
        nums.sort();
        int closestSum = nums[0] + nums[1] + nums[2];

        for (int i = 0; i < nums.length - 2; i++) {
            int left = i + 1;
            int right = nums.length - 1;

            while (left < right) {
                int currentSum = nums[i] + nums[left] + nums[right];

                if (math.abs(currentSum - target) < math.abs(closestSum - target)) {
                    closestSum = currentSum;
                }

                if (currentSum < target) {
                    left++;
                } else if (currentSum > target) {
                    right--;
                } else {
                    return currentSum;
                }
            }
        }

        return closestSum;
    }
}

protected int main() {
    Solution solution = new Solution();
    trace(solution.ThreeSumClosest([-1, 2, 1, -4], 1));
    trace(solution.ThreeSumClosest([0, 0, 0], 1));
    trace(solution.ThreeSumClosest([1, 1, 1, 0], 100));
    return 0;
}

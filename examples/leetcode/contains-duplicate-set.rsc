package main;

public class Solution {
    public bool containsDuplicate(Array<int> nums) {
        Set<int> seen = [];
        for each (int n in nums) {
            if (seen.contains(n)) {
                return true;
            }
            seen.append(n);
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

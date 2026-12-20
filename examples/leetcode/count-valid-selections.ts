function countValidSelections(nums: number[]): number {
    var total = 0, left = 0, count = 0, i: number;
    for (i = 0; i < nums.length; i++) total += nums[i];
    for (i = 0; i < nums.length; i++) {
        if (nums[i] === 0) { var diff = Math.abs(left - (total - left)); if (diff === 0) count += 2; else if (diff === 1) count++; }
        else left += nums[i];
    }
    return count;
}
console.log(countValidSelections([1, 0, 2, 0, 3])); console.log(countValidSelections([0])); console.log(countValidSelections([1, 2, 3]));

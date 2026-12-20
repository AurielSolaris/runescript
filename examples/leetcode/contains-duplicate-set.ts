function containsDuplicate(nums: number[]): boolean {
    var seen = new Set();
    for (var i = 0; i < nums.length; i++) { if (seen.has(nums[i])) return true; seen.add(nums[i]); }
    return false;
}
console.log(containsDuplicate([1, 2, 3, 4, 5])); console.log(containsDuplicate([1, 2, 3, 4, 1]));

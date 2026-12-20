function threeSumClosest(nums: number[], target: number): number {
    nums.sort(function(a: number, b: number): number { return a - b; });
    var closest = nums[0] + nums[1] + nums[2];
    for (var i = 0; i < nums.length - 2; i++) {
        var left = i + 1, right = nums.length - 1;
        while (left < right) {
            var current = nums[i] + nums[left] + nums[right];
            if (Math.abs(current - target) < Math.abs(closest - target)) closest = current;
            if (current < target) left++; else if (current > target) right--; else return current;
        }
    }
    return closest;
}
console.log(threeSumClosest([-1, 2, 1, -4], 1)); console.log(threeSumClosest([0, 0, 0], 1)); console.log(threeSumClosest([1, 1, 1, 0], 100));

function myPow(x: number, n: number): number {
    var i = 0, j = 1;
    while (i < n) { j *= x; i++; }
    if (n < 0) while (i < -n) { j /= x; i++; }
    return j;
}
console.log(myPow(2, 10)); console.log(myPow(2, -2)); console.log(myPow(2, 0)); console.log(myPow(8.88023, 3));

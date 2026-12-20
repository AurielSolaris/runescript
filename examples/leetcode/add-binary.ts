function addBinary(a: string, b: string): string {
    var result: string[] = [], carry = 0, i = a.length - 1, j = b.length - 1;
    while (i >= 0 || j >= 0 || carry > 0) {
        var total = carry;
        if (i >= 0) total += Number(a.charAt(i--));
        if (j >= 0) total += Number(b.charAt(j--));
        result.push(String(total % 2)); carry = Math.floor(total / 2);
    }
    return result.reverse().join("");
}
console.log(addBinary("11", "1")); console.log(addBinary("1010", "1011")); console.log(addBinary("0", "0"));

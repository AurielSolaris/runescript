function myAtoi(s: string): number {
    var i = 0, sign = 1, result = 0;
    while (i < s.length && s.charAt(i) === " ") i++;
    if (i < s.length && (s.charAt(i) === "-" || s.charAt(i) === "+")) { if (s.charAt(i) === "-") sign = -1; i++; }
    var limit = sign < 0 ? 2147483648 : 2147483647;
    while (i < s.length && s.charAt(i) >= "0" && s.charAt(i) <= "9") {
        var digit = Number(s.charAt(i++)); if (result > Math.floor((limit - digit) / 10)) return sign < 0 ? -2147483648 : 2147483647;
        result = result * 10 + digit;
    }
    return sign * result;
}
var inputs = ["42", "   -42", "4193 with words", "words and 987", "-91283472332", "91283472332"];
for (var i = 0; i < inputs.length; i++) console.log(myAtoi(inputs[i]));

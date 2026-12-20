class ListNode {
    val: number; next: ListNode;
    constructor(val: number, next: ListNode) { this.val = val; this.next = next; }
}
function addTwoNumbers(l1: ListNode, l2: ListNode): ListNode {
    var dummy = new ListNode(0, null), cur = dummy, carry = 0;
    while (l1 || l2 || carry) {
        var total = carry;
        if (l1) { total += l1.val; l1 = l1.next; }
        if (l2) { total += l2.val; l2 = l2.next; }
        carry = Math.floor(total / 10); cur.next = new ListNode(total % 10, null); cur = cur.next;
    }
    return dummy.next;
}
var result = addTwoNumbers(new ListNode(2, new ListNode(4, new ListNode(3, null))), new ListNode(5, new ListNode(6, new ListNode(4, null))));
var output = ""; while (result) { output += result.val + " -> "; result = result.next; } console.log(output + "None");

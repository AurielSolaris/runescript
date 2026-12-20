package main;

use "std:io";

public class ListNode {
    public int val;
    public ListNode next;

    public ListNode(int val, ListNode next) {
        this.val = val;
        this.next = next;
    }
}

public class Solution {
    public ListNode addTwoNumbers(ListNode l1, ListNode l2) {
        ListNode left = l1;
        ListNode right = l2;
        ListNode dummy = new ListNode(0, ListNode.null);
        ListNode cur = dummy;
        int carry = 0;

        while (!left.isNull || !right.isNull || carry != 0) {
            int total = carry;
            if (!left.isNull) {
                total += left.val;
                left = left.next;
            }
            if (!right.isNull) {
                total += right.val;
                right = right.next;
            }
            carry = total / 10;
            cur.next = new ListNode(total % 10, ListNode.null);
            cur = cur.next;
        }
        return dummy.next;
    }
}

protected int main() {
    ListNode l1 = new ListNode(2, new ListNode(4, new ListNode(3, ListNode.null)));
    ListNode l2 = new ListNode(5, new ListNode(6, new ListNode(4, ListNode.null)));
    Solution solution = new Solution();
    ListNode result = solution.addTwoNumbers(l1, l2);
    while (!result.isNull) {
        io.print((string) result.val + " -> ");
        result = result.next;
    }
    io.print("None\n");
    return 0;
}

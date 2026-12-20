class ListNode:
    def __init__(self, val=0, next=None):
        self.val = val
        self.next = next

class Solution:
    def addTwoNumbers(self, l1: ListNode | None, l2: ListNode | None) -> ListNode | None:
        x = 0
        y = 0
        place = 1
        while l1:
            x += l1.val * place
            place *= 10
            l1 = l1.next
        place = 1
        while l2:
            y += l2.val * place
            place *= 10
            l2 = l2.next
        z = x + y

        dummy = ListNode()
        cur = dummy
        while True:
            cur.next = ListNode(z % 10)
            cur = cur.next
            z //= 10
            if z == 0:
                break
        return dummy.next

if __name__ == "__main__":
    l1 = ListNode(2, ListNode(4, ListNode(3)))
    l2 = ListNode(5, ListNode(6, ListNode(4)))
    solution = Solution()
    result = solution.addTwoNumbers(l1, l2)
    while result:
        print(result.val, end=" -> ")
        result = result.next
    print("None")
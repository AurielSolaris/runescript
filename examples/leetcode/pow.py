def myPow(x: float, n: int) -> float:
    i = 0
    j = 1.0
    while i < n:
        j *= x
        i += 1
    if n < 0:
        while i < -n:
            j /= x
            i += 1
    return j


if __name__ == "__main__":
    print(myPow(2.0, 10))
    print(myPow(2.0, -2))
    print(myPow(2.0, 0))
    print(myPow(8.88023, 3))

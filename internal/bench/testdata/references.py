from collections import Counter, OrderedDict
from itertools import combinations, groupby


def ledger(xs):
    balance = 5
    for value in xs:
        if value >= -balance:
            balance += value
    return balance


def streak(xs):
    spans = [1] * len(xs)
    for i in range(1, len(xs)):
        if xs[i] > xs[i - 1]:
            spans[i] += spans[i - 1]
    return max(spans, default=0)


def retries(xs):
    last = {}
    count = 0
    for index, key in enumerate(xs):
        count += index - last.get(key, -100) <= 3
        last[key] = index
    return count


def peaks(xs):
    runs = [key for key, _ in groupby(xs)]
    return sum(a < b > c for a, b, c in zip(runs, runs[1:], runs[2:], strict=False))


def inventory(xs):
    items = []
    best = 0
    for x in xs:
        if x == 0:
            items.clear()
        elif x > 0:
            items.append(x)
        elif -x in items:
            items.remove(-x)
        best = max(best, len(set(items)))
    return best


def retention(xs):
    return max(
        (
            end - start
            for start, end in combinations(range(len(xs) + 1), 2)
            if len(set(xs[start:end])) <= 2
        ),
        default=0,
    )


def refunds(xs):
    counts = Counter(xs)
    return counts[0] * (counts[0] - 1) // 2 + sum(
        counts[k] * counts[-k] for k in counts if k > 0
    )


def cache(xs):
    keys = OrderedDict()
    hits = 0
    for x in xs:
        hits += x in keys
        keys[x] = True
        keys.move_to_end(x)
        if len(keys) > 3:
            keys.popitem(last=False)
    return len(xs) - hits


def settlement(xs):
    first = {0: 0}
    total = best = 0
    for i, x in enumerate(xs, 1):
        total += x
        best = max(best, i - first.setdefault(total, i))
    return best


def dispatch(xs):
    free = [0, 0]
    waits = []
    for i, x in enumerate(xs):
        free.sort()
        wait = max(free[0] - i, 0)
        waits.append(wait)
        free[0] = i + wait + abs(x) + 1
    return sum(waits)

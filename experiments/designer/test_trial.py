import random
import unittest

from cases import cases
from data import FORMATS, encode, sample
from run import route
from validate import parse


class Trial(unittest.TestCase):
    def test_roundtrip(self):
        rng = random.Random(42)
        for _ in range(500):
            _, _, rows = sample(rng)
            for fmt in FORMATS:
                self.assertEqual(parse(encode(rows, fmt), fmt), rows)

    def test_reject_bad_outputs(self):
        for text, fmt in [
            ('["entity","book"]', "json"),
            ("noop\nremove|book|name", "lines"),
            ("link|a|b|sometimes", "lines"),
            ("field|a|b|date|false", "lines"),
        ]:
            with self.assertRaises(ValueError):
                parse(text, fmt)

    def test_route(self):
        schema, request, _ = cases[0]
        self.assertEqual(
            [s for s, _ in route(schema, request)],
            ["book genre:string", "book genre:string", "writer"],
        )

    def test_holdout(self):
        rng = random.Random(42)
        held_out = {q for _, q, _ in cases}
        seen = set()
        while len(seen) < 5200:
            s, q, _ = sample(rng)
            self.assertNotIn(q, held_out)
            seen.add((s, q))

    def test_order(self):
        from report import canonical

        one = [
            ["label", "book", "genre", "Shelf"],
            ["field", "book", "pages", "integer"],
        ]
        self.assertEqual(canonical(one), canonical(one[::-1]))
        two = [["entity", "book"], ["entity", "writer"]]
        self.assertNotEqual(canonical(two), canonical(two[::-1]))

    def test_consensus(self):
        from report import consensus

        rows = []
        for fmt in FORMATS:
            for i, plan in enumerate(
                [[["entity", "book"]], [["entity", fmt]], [["entity", "typo"]]], 1
            ):
                rows.append(
                    {
                        "case": i,
                        "run": f"test-tuned-{fmt}",
                        "result": "exact" if i == 1 else "wrong",
                        "answer": encode(plan, fmt),
                    }
                )
        self.assertEqual(consensus(rows, "test"), {"exact": 1, "wrong": 1})

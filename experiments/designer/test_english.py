import unittest
from collections import Counter

from data import initial
from english_data import NAMES, dataset
from english_run import cases, score
from validate import change


class EnglishTest(unittest.TestCase):
    def test_splits(self):
        examples = list(dataset())
        self.assertEqual(len({(s, q) for s, q, _ in examples}), 5200)
        self.assertEqual(
            Counter(g for g, *_ in cases()),
            dict.fromkeys(["field", "edit", "create", "link", "mixed", "guard"], 8),
        )
        for _, schema, _, expected in cases():
            entities = {
                row[1] for row in initial(schema) + expected if row[0] == "entity"
            }
            self.assertTrue(entities.isdisjoint(NAMES))
        for _, _, rows in examples:
            for row in rows:
                change(row)

    def test_varied_examples_preserve_targets(self):
        varied = list(dataset(True))
        self.assertEqual(len({(s, q) for s, q, _ in varied}), 5200)
        for (_, q1, r1), (_, q2, r2) in zip(dataset(), varied, strict=True):
            self.assertEqual(q1, q2.rstrip("."))
            self.assertEqual(r1, r2)

    def test_confirmation_is_independent(self):
        def names(confirm):
            return {
                r[1]
                for _, schema, _, expected in cases(confirm)
                for r in initial(schema) + expected
                if r[0] == "entity"
            }

        self.assertEqual(len(list(cases(True))), 24)
        self.assertTrue(names(True).isdisjoint(names(False) | set(NAMES)))

    def test_valid_is_not_correct(self):
        class Accept:
            def check(self, schema, rows):
                return ""

        result = score(Accept(), "trial fee:decimal", [["noop"]], "remove|trial|fee")
        self.assertEqual(result["result"], "wrong")
        self.assertTrue(result["unexpected"])

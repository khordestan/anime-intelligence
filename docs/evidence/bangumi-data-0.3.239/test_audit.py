import hashlib
from pathlib import Path
import tempfile
import unittest

from audit import COMBINED_TV_KEY, begin_year, judge, pinned_json


def item(title, kind="tv", begin="2026-04-02T00:00:00Z", names=None):
    return {"title": title, "titleTranslate": {"en": names or []},
            "type": kind, "begin": begin, "episodeCount": 13,
            "broadcast": "does not establish any episode", "sites": [{"url": "https://example.test/never-export"}]}


class AuditTest(unittest.TestCase):
    def setUp(self):
        self.case = {"id": "test-season-2", "title": "Synthetic Season 2",
                     "labels": ["テスト Ｓｅａｓｏｎ ２"], "format": "TV",
                     "status": "FINISHED", "year": 2026}

    def test_exact_candidates_keep_seasons_distinct(self):
        case, totals = judge([self.case], [
            item("テスト Season 1"),
            item("テスト Season 2", names=["SYNTHETIC SEASON 2"]),
            item("テスト Season 3"),
        ])
        self.assertEqual(case[0]["labelCandidates"], 1)
        self.assertEqual(totals["format"], {"agrees": 1})
        self.assertEqual(totals["beginYear"], {"agrees": 1})
        self.assertNotIn("episodeCount", case[0])
        self.assertNotIn("broadcast", case[0])
        self.assertNotIn("sites", case[0])

    def test_repeated_label_is_not_broken_by_format_or_year(self):
        case, totals = judge([self.case], [
            item("テスト Season 2", kind="movie", begin="2025-01-03T05:30:00Z"),
            item("テスト Season 2"),
        ])
        self.assertEqual(case[0]["identity"], "ambiguous-label")
        self.assertEqual(totals["beginYear"], {"identity-withheld": 1})
        self.assertNotIn("format", case[0])

    def test_combined_cour_stays_unverified_even_with_one_hit(self):
        row = dict(self.case, id=COMBINED_TV_KEY)
        case, _ = judge([row], [item("テスト Season 2")])
        self.assertEqual(case[0]["identity"], "combined-cour-scope-unverified")
        self.assertNotIn("format", case[0])

    def test_unavailable_format_date_and_unjudged_reference(self):
        row = dict(self.case, year=0)
        case, _ = judge([row], [item("テスト Season 2", kind="special", begin="")])
        self.assertEqual(case[0]["format"], "archive-absent")
        self.assertEqual(case[0]["beginYear"], "reference-unknown")
        case, _ = judge([self.case], [item("テスト Season 2", kind="movie", begin="2026-02-29T05:30:00Z")])
        self.assertEqual(case[0]["format"], "differs")
        self.assertEqual(case[0]["beginYear"], "archive-absent")

    def test_year_boundary_preserves_explicit_offset(self):
        self.assertEqual(begin_year("2025-12-31T23:45:00Z"), 2026)
        for incomplete in ("2026", "2026-01-02", "2026-01-02T13:15:00", ""):
            self.assertIsNone(begin_year(incomplete))

    def test_bad_or_oversize_input_rejects_before_projection(self):
        valid = b'{"ok":1}'
        digest = hashlib.sha256(valid).hexdigest()
        with tempfile.TemporaryDirectory() as work:
            snapshot = Path(work) / "snapshot.json"
            snapshot.write_bytes(valid)
            self.assertEqual(pinned_json(snapshot, len(valid), digest), {"ok": 1})
            for bad in (b'{"no":1}', valid + b' '):
                snapshot.write_bytes(bad)
                with self.assertRaises(ValueError):
                    pinned_json(snapshot, len(valid), digest)


if __name__ == "__main__":
    unittest.main()

import unittest

from audit import REGULAR_TV, URI_PREFIX, compare

CASE = {"edition": "test", "year": 2011, "episodeCount": 148, "labels": ["HUNTER×HUNTER"]}


def row(id="C1", label="ＨＵＮＴＥＲ × ＨＵＮＴＥＲ", **changes):
    return {"@id": URI_PREFIX + id, "@type": REGULAR_TV, "rdfs:label": label,
            "schema:startDate": "2011-10-02", "schema:numberOfEpisodes": "148", **changes}


class AuditTest(unittest.TestCase):
    def result(self, *rows):
        return compare([CASE], rows)[0]

    def test_exact_candidates_keep_disagreements_and_missing(self):
        for total, outcome in [("148", "agrees"), ("149", "conflicts"), (None, "missing-declaration"),
                               (148, "invalid-declaration"), ("0148", "invalid-declaration")]:
            with self.subTest(total=total):
                self.assertEqual(self.result(row(**{"schema:numberOfEpisodes": total}))["outcome"], outcome)

    def test_diagnostics_cannot_supply_a_count(self):
        result = self.result(row(label="HUNTER × HUNTER［新］"), row("C2", label="HUNTER × HUNTER[新]"))
        self.assertEqual(result["outcome"], "no-exact-candidate")
        self.assertEqual([x["collectionId"] for x in result["qualifiedUnscored"]], ["C1", "C2"])
        self.assertNotIn("archiveDeclaredTotal", result)

    def test_exact_ambiguity_fails_closed_even_when_values_agree(self):
        result = self.result(row(), row("C2"))
        self.assertEqual(result["outcome"], "ambiguous-exact-candidates")
        self.assertNotIn("archiveDeclaredTotal", result)

    def test_wrong_year_format_or_conflicting_date_does_not_match(self):
        result = self.result(
            row(**{"schema:startDate": "1999-10-16"}),
            row("C2", **{"@type": "class:AnimationMovie"}),
            row("C3", **{"schema:datePublished": "2012-01-01"}),
            row("C4", **{"schema:startDate": "2011"}),
        )
        self.assertEqual(result["exactCandidates"], [])


if __name__ == "__main__":
    unittest.main()

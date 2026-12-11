"""Audit one licensed, pinned local export; emit no source rows or links."""
import argparse
from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
import hashlib
import json
from pathlib import Path
import re
import sys
import unicodedata

SOURCE_SHA256 = "facc594292ce88a4fcd826ad7ad99890deff59d2030c565006a4bd59b4af50e6"
SOURCE_SIZE = 7943886
REFERENCE_SHA256 = "7afb4a29584f5ffbdcd4c596480796fd6d46d89188857ae62ec742516ed5c0f8"
COMBINED_TV_KEY = "58b58ab0-7398-8992-882a-45b483517288"
FORMATS = {"tv": "TV", "web": "ONA", "movie": "MOVIE", "ova": "OVA"}
TIMESTAMP = re.compile(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?(?:Z|[+-]\d{2}:\d{2})\Z")
JST = timezone(timedelta(hours=9))


def pinned_json(path, size, digest):
    with path.open("rb") as source:
        payload = source.read(size + 1)
    if len(payload) > size or hashlib.sha256(payload).hexdigest() != digest:
        raise ValueError("input does not match the pinned SHA-256")
    return json.loads(payload)


def key(label):
    # Keep punctuation and ordinals. Do not equate Part 2 with Season 2.
    return " ".join(unicodedata.normalize("NFKC", label).casefold().split())


def begin_year(value):
    if not isinstance(value, str) or not TIMESTAMP.fullmatch(value):
        return None
    try:
        return datetime.fromisoformat(value.replace("Z", "+00:00")).astimezone(JST).year
    except (ValueError, OverflowError):
        return None


def judge(cases, items):
    index = defaultdict(set)
    for position, row in enumerate(items):
        original = row.get("title")
        translated = row.get("titleTranslate") or {}
        languages = [translated.get(language) or [] for language in ("ja", "en")]
        # Nothing from the source title, broadcast, URLs or IDs enters output.
        for label in [original, *languages[0], *languages[1]]:
            if isinstance(label, str) and label and key(label):
                index[key(label)].add(position)

    assessments = []
    for case in cases:
        choices = set()
        for label in [case["title"], *case["labels"]]:
            choices.update(index[key(label)])
        result = {"id": case["id"], "title": case["title"], "status": case["status"],
                  "labelCandidates": len(choices)}
        if not choices:
            result["identity"] = "missing-label"
        elif len(choices) > 1:
            result["identity"] = "ambiguous-label"
        elif case["id"] == COMBINED_TV_KEY:
            # One archive series label does not prove which of the two
            # cours it covers, and this source exposes no episode list.
            result["identity"] = "combined-cour-scope-unverified"
        else:
            result["identity"] = "unique-label-only"
            row = items[next(iter(choices))]
            format_candidate = FORMATS.get(row.get("type"))
            year_candidate = begin_year(row.get("begin"))
            for field, expectation, candidate in (
                ("format", case["format"], format_candidate),
                ("beginYear", case["year"], year_candidate),
            ):
                if expectation in ("UNKNOWN", 0):
                    result[field] = "reference-unknown"
                elif candidate is None:
                    result[field] = "archive-absent"
                else:
                    result[field] = "agrees" if candidate == expectation else "differs"
        assessments.append(result)
    totals = {name: dict(sorted(Counter(
        a.get(name, "identity-withheld") for a in assessments).items()))
        for name in ("identity", "format", "beginYear")}
    return assessments, totals


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("export", type=Path)
    args = parser.parse_args()
    try:
        data = pinned_json(args.export, SOURCE_SIZE, SOURCE_SHA256)
        ref_file = Path(__file__).with_name("reference.json")
        reference = pinned_json(ref_file, 16000, REFERENCE_SHA256)
        assessments, totals = judge(reference["cases"], data["items"])
        output = {"version": 1, "sourceSHA256": SOURCE_SHA256,
                  "referenceSHA256": REFERENCE_SHA256,
                  "sourceCaseCount": len(assessments), "totals": totals,
                  "unsupported": ["regular-episode-total", "episode-local-schedule",
                                  "confirmed-release", "language-track", "territory-availability"],
                  "cases": assessments}
    except (ValueError, OSError, TypeError, KeyError) as error:
        print("audit could not read the pinned export and reference: " + type(error).__name__, file=sys.stderr)
        return 1
    print(json.dumps(output, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())

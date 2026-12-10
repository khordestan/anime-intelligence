#!/usr/bin/env python3
"""Read-only, aggregate audit of one pinned MADB file for the fixed cohort."""
import hashlib
import io
import json
import sys
import unicodedata
import zipfile
from datetime import date
from pathlib import Path

HERE = Path(__file__).resolve().parent
DIGEST = "329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129"
MEMBER = "metadata207.json"
ARCHIVE_LIMIT = 8 << 20
MEMBER_LIMIT = 16 << 20
REGULAR_SERIES = "class:AnimationTVRegularSeries"
# These controls were separately reviewed in the earlier identity holdout.
CONTROLS = {"C10836": ("MONSTER", 2004), "C11508": ("CLANNAD", 2007),
            "C11850": ("CLANNAD AFTER STORY", 2008)}


def key(label):
    return "".join(c for c in unicodedata.normalize("NFKC", label).casefold() if c.isalnum())


def full_year(value):
    if not isinstance(value, str):
        return None
    try:
        actual = date.fromisoformat(value)
    except ValueError:
        return None
    return actual.year if actual.isoformat() == value else None


def audit(path):
    with path.open("rb") as source:
        compressed = source.read(ARCHIVE_LIMIT + 1)
    if len(compressed) > ARCHIVE_LIMIT or hashlib.sha256(compressed).hexdigest() != DIGEST:
        raise ValueError("unrecognized MADB archive digest")
    with zipfile.ZipFile(io.BytesIO(compressed)) as archive:
        files = archive.infolist()
        if len(files) != 1 or files[0].filename != MEMBER or not 1 <= files[0].file_size <= MEMBER_LIMIT:
            raise ValueError("unexpected MADB archive layout")
        with archive.open(files[0]) as source:
            raw = source.read(MEMBER_LIMIT + 1)
        if len(raw) != files[0].file_size:
            raise ValueError("unexpected MADB archive member size")
        rows = json.loads(raw)["@graph"]

    cohort = json.loads((HERE / "expected.json").read_text(encoding="utf-8"))["editions"]
    aliases = json.loads((HERE / "madb-regular-tv-aliases.json").read_text(encoding="utf-8"))
    normalized = {family: [key(label) for label in terms] for family, terms in aliases.items()}
    if not isinstance(rows, list) or len(cohort) != 10 or len(normalized) != 6 or any(
        not terms or not all(terms) for terms in normalized.values()
    ):
        raise ValueError("unexpected offline cohort")
    eligible = [row for row in cohort if row["mediaType"] == "TV" and row["status"] == "FINISHED"]
    announced = [row for row in cohort if row["status"] == "ANNOUNCED"]
    other = [row for row in cohort if row not in eligible and row not in announced]

    candidates = dict.fromkeys(normalized, 0)
    controls_seen = set()
    regular_count = 0
    latest_start = latest_publication = 0
    for row in rows:
        if row.get("@type") != REGULAR_SERIES:
            continue
        regular_count += 1
        label = key(row["rdfs:label"])
        start = full_year(row.get("schema:startDate"))
        publication = full_year(row.get("schema:datePublished"))
        latest_start = max(latest_start, start or 0)
        latest_publication = max(latest_publication, publication or 0)
        for family, terms in normalized.items():
            if any(term in label for term in terms):
                candidates[family] += 1
        record_id = row["@id"].rsplit("/", 1)[-1]
        if record_id in CONTROLS:
            expected_label, expected_year = CONTROLS[record_id]
            years = [year for year in (start, publication) if year is not None]
            if label == key(expected_label) and years and set(years) == {expected_year}:
                controls_seen.add(record_id)
    if controls_seen != CONTROLS.keys() or not eligible or not latest_start or not latest_publication:
        raise ValueError("historical controls or audit denominator did not validate")

    archive_year = max(latest_start, latest_publication)
    return {
        "archiveVersion": "1.2.22",
        "archiveSHA256": DIGEST,
        "regularSeriesCollections": regular_count,
        "latestFullStartYear": latest_start,
        "latestFullPublicationYear": latest_publication,
        "historicalControlsMatched": len(controls_seen),
        "cohortExactEditions": len(cohort),
        "finishedTVEditionsInScope": len(eligible),
        "inScopeEditionsNewerThanLatestArchiveYear": sum(row["year"] > archive_year for row in eligible),
        "announcedEditionsNotComparable": len(announced),
        "otherFormatsNotComparable": len(other),
        "subjectFamiliesWithLabelCandidates": sum(n > 0 for n in candidates.values()),
        "labelCandidatesByFamily": candidates,
    }


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: audit-madb-regular-tv.py /path/to/metadata207_json.zip")
    try:
        print(json.dumps(audit(Path(sys.argv[1])), indent=2, sort_keys=True))
    except (OSError, ValueError, KeyError, TypeError, zipfile.BadZipFile) as exc:
        sys.exit(f"MADB audit failed: {exc}")

#!/usr/bin/env python3
"""Compare a fixed alternate-TV cohort without importing archive records."""

import hashlib
import io
import json
import re
import sys
import unicodedata
import zipfile
from datetime import date
from pathlib import Path

HERE = Path(__file__).resolve().parent
DIGEST = "329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129"
REFERENCE_DIGEST = "d5eace50edc943dded23c03941d4cf7e7b8444a933da4b609d899a9b78a7f2a9"
ARCHIVE_LIMIT = 8 << 20
MEMBER_LIMIT = 16 << 20
REGULAR_TV = "class:AnimationTVRegularSeries"
URI_PREFIX = "https://mediaarts-db.artmuseums.go.jp/id/"


def key(label):
    return "".join(c for c in unicodedata.normalize("NFKC", label).casefold() if c.isalnum())


def matches_year(row, year):
    years = set()
    for field in ("schema:startDate", "schema:datePublished"):
        value = row.get(field)
        if value is None:
            continue
        if not isinstance(value, str):
            return False
        try:
            actual = date.fromisoformat(value)
        except ValueError:
            return False
        if actual.isoformat() != value:
            return False
        years.add(actual.year)
    return years == {year}


def entry(row):
    uri = row["@id"]
    if not uri.startswith(URI_PREFIX) or not re.fullmatch(r"C[0-9]+", uri[len(URI_PREFIX):]):
        raise ValueError("unexpected archive collection ID")
    return {"collectionId": uri[len(URI_PREFIX):], "label": row["rdfs:label"]}


def compare(cases, rows):
    findings = []
    for case in cases:
        aliases = {key(label) for label in case["labels"]}
        exact, qualifier = [], []
        for row in rows:
            if row.get("@type") != REGULAR_TV or not matches_year(row, case["year"]):
                continue
            label = unicodedata.normalize("NFKC", row["rdfs:label"]).strip()
            if key(label) in aliases:
                exact.append(row)
            elif label.endswith("[新]") and key(label[:-3]) in aliases:
                # A suffix-relaxed lookup is diagnostic only. Never score it.
                qualifier.append(entry(row))
        candidates = sorted((entry(row) for row in exact), key=lambda row: row["collectionId"])
        result = {
            "edition": case["edition"], "year": case["year"], "expectedRegularTotal": case["episodeCount"],
            "exactCandidates": candidates, "qualifiedUnscored": sorted(qualifier, key=lambda row: row["collectionId"]),
            "outcome": "no-exact-candidate" if not exact else "ambiguous-exact-candidates",
        }
        if len(exact) == 1:
            raw = exact[0].get("schema:numberOfEpisodes")
            if raw is None:
                result["outcome"] = "missing-declaration"
            elif not isinstance(raw, str) or not re.fullmatch(r"[1-9][0-9]{0,5}", raw) or int(raw) > 100000:
                result["outcome"] = "invalid-declaration"
            else:
                result["archiveDeclaredTotal"] = int(raw)
                result["outcome"] = "agrees" if int(raw) == case["episodeCount"] else "conflicts"
        findings.append(result)
    return findings


def audit(path):
    raw_reference = (HERE / "reference.json").read_bytes()
    if hashlib.sha256(raw_reference).hexdigest() != REFERENCE_DIGEST:
        raise ValueError("frozen reference digest changed")
    reference = json.loads(raw_reference)
    with path.open("rb") as source:
        compressed = source.read(ARCHIVE_LIMIT + 1)
    if len(compressed) > ARCHIVE_LIMIT or hashlib.sha256(compressed).hexdigest() != DIGEST:
        raise ValueError("unrecognized MADB archive digest")
    with zipfile.ZipFile(io.BytesIO(compressed)) as archive:
        members = archive.infolist()
        if (len(members) != 1 or members[0].filename != "metadata207.json"
                or not 1 <= members[0].file_size <= MEMBER_LIMIT):
            raise ValueError("unexpected MADB archive layout")
        with archive.open(members[0]) as source:
            raw = source.read(MEMBER_LIMIT + 1)
        if len(raw) != members[0].file_size:
            raise ValueError("unexpected MADB archive member size")
        rows = json.loads(raw)["@graph"]
    findings = compare(reference["cohort"], rows)
    return {
        "archiveVersion": reference["archiveVersion"], "archiveSHA256": DIGEST,
        "referenceSHA256": REFERENCE_DIGEST, "comparedBaseCommit": reference["baseCommit"],
        "findings": findings,
    }


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: audit.py /path/to/metadata207_json.zip")
    try:
        print(json.dumps(audit(Path(sys.argv[1])), ensure_ascii=False, indent=2))
    except (OSError, ValueError, KeyError, TypeError, zipfile.BadZipFile) as exc:
        sys.exit(f"MADB audit failed: {exc}")

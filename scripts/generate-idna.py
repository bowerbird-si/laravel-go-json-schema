#!/usr/bin/env python3
"""Regenerate the compact IDNA tables from Unicode's pinned UCD files."""

from pathlib import Path
from urllib.request import urlopen


VERSION = "17.0.0"
BASE = f"https://www.unicode.org/Public/{VERSION}/"
OUTPUT = Path(__file__).resolve().parents[1] / "idna-data.txt"


def fetch(path):
    with urlopen(BASE + path, timeout=30) as response:
        return response.read().decode("utf-8").splitlines()


def records(path):
    for line in fetch(path):
        data = line.partition("#")[0].strip()
        if data:
            yield [field.strip() for field in data.split(";")]


def interval(field):
    first, _, last = field.partition("..")
    return int(first, 16), int(last or first, 16)


def generate():
    lines = [f"# Unicode {VERSION}. Regenerate with scripts/generate-idna.py. See NOTICE."]
    remaps = {
        "valid": "v", "mapped": "m", "ignored": "i", "deviation": "v",
        "disallowed": "x", "disallowed_STD3_valid": "x", "disallowed_STD3_mapped": "x",
    }
    for fields in records("idna/IdnaMappingTable.txt"):
        first, last = interval(fields[0])
        status = remaps[fields[1]]
        # Exclude characters identified as invalid under IDNA2008, while
        # retaining compatibility mappings for user-supplied Unicode labels.
        if len(fields) > 3 and fields[3] == "NV8":
            status = "x"
        mapping = fields[2].split() if status == "m" else []
        lines.append(" ".join(["m", f"{first:X}", f"{last:X}", status, *mapping]))

    for table, file, default in [
        ("j", "ucd/extracted/DerivedJoiningType.txt", "U"),
        ("b", "ucd/extracted/DerivedBidiClass.txt", "L"),
    ]:
        ranges = sorted((interval(fields[0]), fields[1]) for fields in records(file) if fields[1] != default)
        lines.extend(f"{table} {first:X} {last:X} {value}" for (first, last), value in ranges)

    excluded = set()
    for fields in records("ucd/DerivedNormalizationProps.txt"):
        if fields[1] == "Full_Composition_Exclusion":
            first, last = interval(fields[0])
            excluded.update(range(first, last + 1))

    for fields in records("ucd/UnicodeData.txt"):
        code = fields[0]
        if fields[3] != "0":
            lines.append(f"k {code} {fields[3]}")
        decomposition = fields[5].split()
        if decomposition and not decomposition[0].startswith("<"):
            lines.append(" ".join(["d", code, *decomposition]))
            if len(decomposition) == 2 and int(code, 16) not in excluded:
                lines.append(" ".join(["c", *decomposition, code]))
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    OUTPUT.write_text(generate(), encoding="utf-8")

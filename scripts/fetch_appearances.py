#!/usr/bin/env python3
"""Print the XBDE appearance catalog as TSV from extracted BDAT tables."""

import html
import re
import sys
from pathlib import Path
from urllib.request import urlopen

BASE = "https://xenobladedata.github.io/xb1de/bdat/bdat_common/"


def rows(name):
    if len(sys.argv) > 1:
        page = (Path(sys.argv[1]) / name).read_text()
    else:
        with urlopen(BASE + name, timeout=30) as response:
            page = response.read().decode()
    for row in re.findall(r'<tr id="[0-9]+">(.*?)</tr>', page, re.S):
        cells = re.findall(r'<td[^>]*>(.*?)</td>', row, re.S)
        yield [html.unescape(re.sub(r'<[^>]*>', '', cell)).strip() for cell in cells]


def main():
    print("character", "row", "slots", "name", sep="\t")
    for pc in [*range(1, 9), 14, 15]:
        for kind in ["Weapon", "Armor"]:
            for cells in rows(f"MNU_Style{kind}Pc{pc:02d}.html"):
                if not cells[2] or not int(cells[-1]):
                    continue
                slots = "0" if kind == "Weapon" else "".join(
                    str(i) for i, flag in enumerate(cells[3:8], 1) if flag == "1"
                )
                if slots:
                    print(pc, cells[0], slots, cells[2], sep="\t")


if __name__ == "__main__":
    main()

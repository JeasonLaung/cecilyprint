#!/usr/bin/env python3
"""Restore the cleaned About pages from the Starpleats SQL backup. Dry run by default."""

import argparse
from pathlib import Path

from import_beike_catalog import connection


BACKUP = Path(__file__).resolve().parents[1] / "starpleats_2026-10-14_102208.sql"
PREFIX = "INSERT INTO `content_entries` VALUES "
COLUMNS = (
    "created_at", "updated_at", "deleted_at", "type", "locale", "slug", "title",
    "excerpt", "body", "cover_image", "icon", "author", "seo_title",
    "seo_description", "status", "published_at", "sort_order",
)
ESCAPES = {"0": "\0", "b": "\b", "n": "\n", "r": "\r", "t": "\t", "Z": "\x1a"}


def backup_rows():
    with BACKUP.open() as source:
        statement = next(line[len(PREFIX):] for line in source if line.startswith(PREFIX))
    rows, row, value = [], [], ""
    quoted = False
    depth = 0
    index = 0
    while index < len(statement):
        char = statement[index]
        if quoted and char == "\\":
            index += 1
            value += ESCAPES.get(statement[index], statement[index])
        elif char == "'":
            quoted = not quoted
        elif not quoted and char == "(":
            depth, row, value = 1, [], ""
        elif not quoted and depth and char == ",":
            row.append(None if value == "NULL" else value)
            value = ""
        elif not quoted and depth and char == ")":
            row.append(None if value == "NULL" else value)
            rows.append(row)
            depth = 0
        elif depth:
            value += char
        index += 1
    pages = [dict(zip(COLUMNS, row[1:])) for row in rows if row[4] == "page" and row[6] == "about"]
    for page in pages:
        # The live source places this heading before its final video gallery.
        marker = '<div class="about-media-grid">'
        position = page["body"].rfind(marker)
        if position >= 0 and "Pleating &amp; Ironing Space" not in page["body"]:
            page["body"] = page["body"][:position] + "<h2>Pleating &amp; Ironing Space</h2>\n" + page["body"][position:]
    return pages


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--execute", action="store_true")
    args = parser.parse_args()
    rows = backup_rows()
    if {row["locale"] for row in rows} != {"en", "es"} or any(not row["body"] for row in rows):
        raise ValueError("Backup must contain nonempty English and Spanish About pages")
    print("About pages in backup:", [(row["locale"], row["title"], len(row["body"])) for row in rows])
    if not args.execute:
        print("Dry run. Pass --execute to import missing pages.")
        return
    with connection() as db:
        with db.cursor() as cursor:
            for row in rows:
                cursor.execute("SELECT id FROM starpleats.content_entries WHERE type='page' AND locale=%s AND slug='about'", (row["locale"],))
                if cursor.fetchone():
                    print(f"Skipping existing {row['locale']} About page")
                    continue
                cursor.execute(
                    "INSERT INTO starpleats.content_entries (" + ",".join(COLUMNS) + ") VALUES (" + ",".join(["%s"] * len(COLUMNS)) + ")",
                    tuple(row[column] for column in COLUMNS),
                )
                print(f"Imported {row['locale']} About page")
        db.commit()


if __name__ == "__main__":
    main()

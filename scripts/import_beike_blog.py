#!/usr/bin/env python3
"""Import active Beike articles into Starpleats Blog. Dry run by default."""

import argparse
import html
import mimetypes
import re
from pathlib import Path
from urllib.parse import unquote, urlsplit

from import_beike_catalog import connection, slug


OSS_HOST = "starweekmall-1302398453.cos.ap-singapore.myqcloud.com"
SRC = re.compile(r'(<img\b[^>]*?\bsrc\s*=\s*)(["\'])(.*?)(\2)', re.I | re.S)


def image_key(value):
    value = html.unescape((value or "").strip())
    parsed = urlsplit(value)
    if parsed.scheme and parsed.scheme not in ("http", "https", "oss"):
        return None
    if parsed.scheme in ("http", "https") and parsed.netloc.lower() not in (
        OSS_HOST, "starweekmall.com", "www.starweekmall.com"
    ):
        return None
    path = unquote(parsed.path).lstrip("/")
    if parsed.scheme == "oss":
        path = (parsed.netloc + "/" + path).strip("/")
    if not path or ".." in path.split("/"):
        return None
    return path if path.startswith("catalog/") or path == "Quotation Rules.png" else None


def plain(value):
    return re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", value or ""))).strip()


def body_images(body, assets):
    def replace(match):
        key = image_key(match.group(3))
        if not key:
            return match.group(0)
        assets.add(key)
        return match.group(1) + match.group(2) + "oss://" + key + match.group(4)

    return SRC.sub(replace, body or "")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--execute", action="store_true")
    args = parser.parse_args()
    db = connection()
    try:
        with db.cursor() as cursor:
            cursor.execute("""SELECT p.id,p.image,p.position,p.author,p.created_at,p.updated_at,
                           d.locale,d.title,d.summary,d.content,d.meta_title,d.meta_description
                           FROM beike.pages p
                           JOIN beike.page_categories cat ON cat.id=p.page_category_id AND cat.active=1
                           JOIN beike.page_descriptions d ON d.page_id=p.id AND d.locale IN ('en','es')
                           WHERE p.active=1 ORDER BY p.id,d.locale""")
            rows = cursor.fetchall()
            print(f"Source: {len(rows)} localized records across {len(set(row['id'] for row in rows))} active articles")
            if not args.execute:
                print("Dry run. Pass --execute to import.")
                return

            assets = set()
            inserted = 0
            for row in rows:
                article_slug = (slug(row["title"])[:135] or "article") + f"-beike-{row['id']}"
                cover_key = image_key(row["image"])
                if cover_key:
                    assets.add(cover_key)
                body = body_images(row["content"], assets)
                cursor.execute("SELECT id FROM starpleats.content_entries WHERE type='blog' AND locale=%s AND slug=%s",
                               (row["locale"], article_slug))
                if cursor.fetchone():
                    continue
                excerpt = plain(row["summary"]) or plain(row["content"])[:240] or row["title"]
                seo_title = row["meta_title"] or row["title"]
                seo_description = row["meta_description"] or excerpt
                cursor.execute("""INSERT INTO starpleats.content_entries
                    (created_at,updated_at,type,locale,slug,title,excerpt,body,cover_image,icon,author,
                     seo_title,seo_description,status,published_at,sort_order)
                    VALUES (%s,%s,'blog',%s,%s,%s,%s,%s,%s,'',%s,%s,%s,'published',%s,%s)""",
                    (row["created_at"], row["updated_at"], row["locale"], article_slug,
                     row["title"][:255], excerpt, body,
                     "oss://" + cover_key if cover_key else "", (row["author"] or "Starpleats")[:96],
                     seo_title[:255], seo_description[:500], row["created_at"], row["position"]))
                inserted += 1

            for key in assets:
                name = Path(key).name
                cursor.execute("""INSERT INTO starpleats.file_assets
                    (created_at,updated_at,path,name,extension,mime_type,size,url,uploader_id,uploader,tags)
                    VALUES (NOW(3),NOW(3),%s,%s,%s,%s,0,%s,0,'beike import','beike,blog')
                    ON DUPLICATE KEY UPDATE url=VALUES(url)""",
                    ("beike/blog/" + key, name[:255], Path(name).suffix.lower()[:16],
                     (mimetypes.guess_type(name)[0] or "image/jpeg")[:64], "oss://" + key))
            db.commit()
            print(f"Inserted {inserted} Blog records; registered {len(assets)} image references")
    finally:
        db.close()


if __name__ == "__main__":
    main()

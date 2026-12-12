#!/usr/bin/env python3
"""Import Beike catalogue records into Starpleats' wholesale catalogue.

The source database must already have been restored. Run with --execute to write;
without it, this prints a source summary. The import is safe to repeat: source IDs
are encoded in product slugs, while categories are matched by slug.
"""

import argparse
import html
import json
import mimetypes
import re
from pathlib import Path

import pymysql


ROOT = Path(__file__).resolve().parents[1]
OSS_BASE = "https://starweekmall-1302398453.cos.ap-singapore.myqcloud.com"
EXTRA_CATEGORIES = {
    "pleating-methods-finishes": "Pleating Methods & Finishes",
    "pleated-garment-designs": "Pleated Garment Designs",
}


def connection():
    text = (ROOT / "backend/.env").read_text()
    dsn = re.search(r"^MYSQL_DSN=(.*)$", text, re.M).group(1).strip().strip('"\'')
    match = re.fullmatch(r"([^:]+):([^@]+)@tcp\(([^:]+):(\d+)\)/([^?]+).*", dsn)
    user, password, host, port, _ = match.groups()
    return pymysql.connect(host=host, port=int(port), user=user, password=password,
                           charset="utf8mb4", autocommit=False,
                           cursorclass=pymysql.cursors.DictCursor)


def slug(value):
    return re.sub(r"[^a-z0-9]+", "-", value.lower()).strip("-")[:100]


def plain(value):
    value = re.sub(r"<[^>]+>", " ", value or "")
    return re.sub(r"\s+", " ", html.unescape(value)).strip()


def image_key(value):
    value = (value or "").strip()
    if value.startswith(OSS_BASE):
        value = value[len(OSS_BASE):]
    elif value.startswith("http://") or value.startswith("https://"):
        return None
    value = value.lstrip("/")
    if not value.startswith("catalog/") or ".." in value.split("/"):
        return None
    return value


def execute(cursor, sql, args=()):
    cursor.execute(sql, args)
    return cursor


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--execute", action="store_true")
    parser.add_argument("--include-inactive", action="store_true")
    args = parser.parse_args()
    db = connection()
    try:
        with db.cursor() as cursor:
            execute(cursor, "SELECT id,parent_id,position,active FROM beike.categories")
            categories = cursor.fetchall()
            execute(cursor, "SELECT category_id,locale,name,content,meta_title,meta_description FROM beike.category_descriptions WHERE locale='en'")
            category_text = {row["category_id"]: row for row in cursor.fetchall()}
            execute(cursor, """SELECT p.id,p.active,p.position,p.images,p.created_at,p.updated_at,
                       d.name,d.content,d.meta_title,d.meta_description,
                       s.sku, (SELECT GROUP_CONCAT(DISTINCT pc.category_id ORDER BY pc.id)
                               FROM beike.product_categories pc WHERE pc.product_id=p.id) category_ids
                       FROM beike.products p
                       JOIN beike.product_descriptions d ON d.product_id=p.id AND d.locale='en'
                       JOIN beike.product_skus s ON s.product_id=p.id AND s.is_default=1
                       WHERE p.deleted_at IS NULL""")
            products = cursor.fetchall()
            if not args.include_inactive:
                products = [p for p in products if p["active"]]
            print(f"Source: {len(categories)} categories, {len(products)} selected products; "
                  f"{sum(not p['category_ids'] for p in products)} lack a category")
            if not args.execute:
                print("Dry run. Pass --execute to import.")
                return

            category_ids = {}
            for category in categories:
                source = category_text[category["id"]]
                key = slug(source["name"])
                execute(cursor, """INSERT INTO starpleats.catalog_categories
                         (created_at,updated_at,slug,parent_id,image_url,pinned,sort_order,status)
                         VALUES (NOW(3),NOW(3),%s,NULL,'',0,%s,%s)
                         ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)""",
                        (key, category["position"], "active" if category["active"] else "disabled"))
                category_ids[str(category["id"])] = cursor.lastrowid
                execute(cursor, """INSERT INTO starpleats.catalog_category_translations
                         (created_at,updated_at,category_id,locale,name,description,meta_title,meta_description)
                         VALUES (NOW(3),NOW(3),%s,'en',%s,%s,%s,%s)
                         ON DUPLICATE KEY UPDATE name=VALUES(name),description=VALUES(description),
                         meta_title=VALUES(meta_title),meta_description=VALUES(meta_description),updated_at=NOW(3)""",
                        (cursor.lastrowid, source["name"][:180], plain(source["content"]),
                         (source["meta_title"] or source["name"])[:255],
                         (source["meta_description"] or plain(source["content"]))[:500]))
            for key, name in EXTRA_CATEGORIES.items():
                execute(cursor, """INSERT INTO starpleats.catalog_categories
                         (created_at,updated_at,slug,parent_id,image_url,pinned,sort_order,status)
                         VALUES (NOW(3),NOW(3),%s,NULL,'',0,0,'active')
                         ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)""", (key,))
                category_ids[key] = cursor.lastrowid
                execute(cursor, """INSERT INTO starpleats.catalog_category_translations
                         (created_at,updated_at,category_id,locale,name,description,meta_title,meta_description)
                         VALUES (NOW(3),NOW(3),%s,'en',%s,%s,%s,%s)
                         ON DUPLICATE KEY UPDATE name=VALUES(name),description=VALUES(description),
                         meta_title=VALUES(meta_title),meta_description=VALUES(meta_description),updated_at=NOW(3)""",
                        (cursor.lastrowid, name, name, name + " | Starpleats",
                         "Explore " + name.lower() + " for wholesale and custom production."))

            assets = set()
            for product in products:
                names = [s for s in (product["category_ids"] or "").split(",") if s in category_ids]
                if names:
                    category_id = category_ids[names[0]]
                else:
                    garment = bool(re.search(r"\b(dress|skirt|top|shirt|trouser|pants|jacket|garment|gown|hijab|shawl)\b",
                                             product["name"], re.I))
                    category_id = category_ids["pleated-garment-designs" if garment else "pleating-methods-finishes"]
                product_slug = (slug(product["name"])[:105] or "product") + f"-beike-{product['id']}"
                summary = plain(product["content"])[:500]
                if not summary:
                    summary = product["name"].strip()[:500]
                # Source prices are zero or retail values, not verified wholesale prices.
                execute(cursor, """INSERT INTO starpleats.catalog_products
                         (created_at,updated_at,category_id,slug,sku,primary_image_id,moq,unit,unit_price,pinned,sort_order,status)
                         VALUES (%s,%s,%s,%s,%s,NULL,NULL,'piece',NULL,0,%s,%s)
                         ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)""",
                        (product["created_at"], product["updated_at"], category_id,
                         product_slug, product["sku"], product["position"],
                         "active" if product["active"] else "draft"))
                product_id = cursor.lastrowid
                description = (product["content"] or "").replace(OSS_BASE + "/", "oss://")
                execute(cursor, """INSERT INTO starpleats.catalog_product_translations
                         (created_at,updated_at,product_id,locale,name,summary,description,meta_title,meta_description)
                         VALUES (NOW(3),NOW(3),%s,'en',%s,%s,%s,%s,%s)
                         ON DUPLICATE KEY UPDATE name=VALUES(name),summary=VALUES(summary),description=VALUES(description),
                         meta_title=VALUES(meta_title),meta_description=VALUES(meta_description),updated_at=NOW(3)""",
                        (product_id, product["name"][:180], summary, description,
                         (product["meta_title"] or product["name"])[:255],
                         (product["meta_description"] or summary)[:500]))
                images = product["images"]
                if isinstance(images, str):
                    images = json.loads(images)
                for index, source_path in enumerate(images or []):
                    key = image_key(source_path)
                    if not key:
                        continue
                    assets.add(key)
                    uri = "oss://" + key
                    execute(cursor, """SELECT id FROM starpleats.catalog_product_images
                             WHERE product_id=%s AND url=%s LIMIT 1""", (product_id, uri))
                    row = cursor.fetchone()
                    if row:
                        image_id = row["id"]
                    else:
                        execute(cursor, """INSERT INTO starpleats.catalog_product_images
                                 (created_at,updated_at,product_id,url,sort_order)
                                 VALUES (NOW(3),NOW(3),%s,%s,%s)""", (product_id, uri, index))
                        image_id = cursor.lastrowid
                    if index == 0:
                        execute(cursor, "UPDATE starpleats.catalog_products SET primary_image_id=%s WHERE id=%s", (image_id, product_id))
                    execute(cursor, """INSERT INTO starpleats.catalog_product_image_translations
                             (created_at,updated_at,image_id,locale,alt)
                             VALUES (NOW(3),NOW(3),%s,'en',%s)
                             ON DUPLICATE KEY UPDATE alt=VALUES(alt)""",
                            (image_id, product["name"][:255]))
            db.commit()
            print(f"Imported {len(products)} products and {len(assets)} unique image references")

            # File metadata is written after the catalogue transaction succeeds.
            execute(cursor, """INSERT INTO starpleats.admin_settings
                     (created_at,updated_at,`key`,value,encrypted,is_secret,group_name)
                     VALUES (NOW(3),NOW(3),'files.oss_public_url',%s,'',0,'files')
                     ON DUPLICATE KEY UPDATE value=VALUES(value),updated_at=NOW(3)""", (OSS_BASE,))
            for key in assets:
                path = "beike/" + key
                name = Path(key).name
                ext = Path(name).suffix.lower()
                execute(cursor, """INSERT INTO starpleats.file_assets
                         (created_at,updated_at,path,name,extension,mime_type,size,url,uploader_id,uploader,tags)
                         VALUES (NOW(3),NOW(3),%s,%s,%s,%s,0,%s,0,'beike import','beike')
                         ON DUPLICATE KEY UPDATE url=VALUES(url),updated_at=NOW(3)""",
                        (path, name[:255], ext[:16], (mimetypes.guess_type(name)[0] or "image/jpeg")[:64], "oss://" + key))
            db.commit()
            print(f"Registered {len(assets)} images in the backend file manager")
    finally:
        db.close()


if __name__ == "__main__":
    main()

"""Prepare transparent STARPLEATS assets from the supplied brand artwork.

Run with Python and Pillow from the repository root. The original artwork is
kept in reference/brand; the symbol and lettering are extracted, never retyped.
"""

from pathlib import Path

from PIL import Image, ImageOps

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "reference/brand/starpleats-original.png"
PUBLIC = ROOT / "frontend/public"
ADMIN = ROOT / "backend/web/public"
INK = (100, 91, 77)  # #645b4d, sampled from the supplied artwork.
LIGHT = (245, 241, 234)


def extract(source: Image.Image, region: tuple[int, int, int, int]) -> Image.Image:
    crop = source.crop(region)
    grey = ImageOps.grayscale(crop)
    bounds = grey.point(lambda value: 255 if value < 180 else 0).getbbox()
    if bounds is None:
        raise ValueError("The supplied artwork does not contain the expected logo.")
    left, top, right, bottom = bounds
    crop = crop.crop((left - 3, top - 3, right + 3, bottom + 3))
    # Flatten the scanned paper texture while retaining antialiased contours.
    alpha = ImageOps.grayscale(crop).point(
        lambda value: round(max(0, min(1, (240 - value) / 100)) * 255)
    )
    result = Image.new("RGBA", crop.size, INK)
    result.putalpha(alpha)
    return result


def resize_height(image: Image.Image, height: int) -> Image.Image:
    return image.resize(
        (round(image.width * height / image.height), height), Image.Resampling.LANCZOS
    )


def tint(image: Image.Image, color: tuple[int, int, int]) -> Image.Image:
    result = Image.new("RGBA", image.size, color)
    result.putalpha(image.getchannel("A"))
    return result


def square_icon(mark: Image.Image, size: int, background=None) -> Image.Image:
    icon = Image.new("RGBA", (size, size), background or (0, 0, 0, 0))
    symbol = resize_height(mark, round(size * 0.82))
    icon.alpha_composite(symbol, ((size - symbol.width) // 2, (size - symbol.height) // 2))
    return icon


def main() -> None:
    source = Image.open(SOURCE).convert("RGB")
    mark = extract(source, (350, 250, 900, 765))
    wordmark = extract(source, (120, 765, 1140, 940))
    symbol = resize_height(mark, 200)
    gap = 38
    horizontal = Image.new("RGBA", (symbol.width + gap + wordmark.width, 208))
    horizontal.alpha_composite(symbol, (0, 4))
    horizontal.alpha_composite(wordmark, (symbol.width + gap, (208 - wordmark.height) // 2))

    stacked = Image.new("RGBA", (wordmark.width + 16, mark.height + 48 + wordmark.height + 16))
    stacked.alpha_composite(mark, ((stacked.width - mark.width) // 2, 8))
    stacked.alpha_composite(wordmark, (8, mark.height + 56))

    brand_dir = PUBLIC / "brand"
    admin_brand_dir = ADMIN / "brand"
    brand_dir.mkdir(parents=True, exist_ok=True)
    admin_brand_dir.mkdir(parents=True, exist_ok=True)
    assets = {
        "starpleats-horizontal.png": horizontal,
        "starpleats-horizontal-light.png": tint(horizontal, LIGHT),
        "starpleats-mark.png": mark,
        "starpleats-stacked.png": stacked,
    }
    for filename, image in assets.items():
        image.save(brand_dir / filename, optimize=True)
    for filename in ("starpleats-horizontal.png", "starpleats-mark.png"):
        assets[filename].save(admin_brand_dir / filename, optimize=True)

    favicon = square_icon(mark, 64)
    # Keep the star visible when the browser tab uses a dark background.
    light_mark = tint(mark, (190, 179, 160))
    for directory in (PUBLIC, ADMIN):
        favicon.save(directory / "favicon.png", optimize=True)
        square_icon(light_mark, 64).save(directory / "favicon-dark.png", optimize=True)
        square_icon(mark, 180, (255, 255, 255, 255)).save(directory / "apple-touch-icon.png", optimize=True)

    social = Image.new("RGB", (1200, 630), "white")
    lockup = resize_height(stacked, 430)
    social.paste(lockup, ((1200 - lockup.width) // 2, 100), lockup)
    social.save(brand_dir / "starpleats-social.png", optimize=True)

    for path in sorted(brand_dir.glob("*.png")):
        with Image.open(path) as image:
            print(f"{path.relative_to(ROOT)}: {image.width}x{image.height}, {path.stat().st_size:,} bytes")


if __name__ == "__main__":
    main()

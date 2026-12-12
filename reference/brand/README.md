# STARPLEATS brand artwork

`starpleats-original.png` is the brand artwork supplied by the user. It is the
source for the star and pleat symbol and the uppercase serif lettering. Do not
replace the lettering with a system font or redraw the symbol.

The sampled brand ink is **#645b4d**. The footer uses a warm light version
(**#f5f1ea**) on the existing dark background. The horizontal lockup always puts
the symbol to the left of the wordmark, including on narrow screens.

Run `python scripts/prepare-brand-assets.py` from the project root with Pillow
installed to regenerate the transparent PNG assets, browser icons and social
sharing image. The script removes paper texture, preserves antialiased edges
and keeps asset dimensions stable. Public assets live in `frontend/public/brand`;
the admin uses matching copies in `backend/web/public/brand`.

The stacked original arrangement remains available for structured brand data.
Product images continue to use the backend file manager.

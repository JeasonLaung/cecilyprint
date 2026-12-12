# Starpleats project rules
- Keep the inherited backend modules intact except where the wholesale catalogue replaces the former iPhone product UI.
- Make database schema and permission changes in `backend/update.sql`; server startup must not migrate or seed data.
- Use the backend file manager for product images.
- English (`en`) is the content baseline; Spanish (`es`) mirrors the same public page structure.
- Every public page needs useful, specific copy, a canonical URL, language alternates, and SEO/GEO-friendly structure.
- Locale identifiers in routes and APIs use ISO 639-1 base language codes.
- UI styling should prioritize spacing, typography, color, and layout over decorative borders. Minimize borders as a beautification choice unless the user explicitly requests them; retain borders only where needed for clear interaction or accessibility.

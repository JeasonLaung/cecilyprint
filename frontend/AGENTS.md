# Frontend conventions
- `en` is the source locale; `es` mirrors its page structure.
- Public pages use `src/pages/_templates` and translated JSON in `src/content`.
- Keep UI components and display sections in `src/components`; page templates assemble them and provide page data and SEO metadata.
- Keep canonical URLs, language alternates, descriptive titles, summaries, and structured data aligned with visible content.
- Use the semantic colors in `src/styles/global.css`; maintain responsive layouts.
- Product facts come from `/api/public/wholesale`, not duplicated frontend content.

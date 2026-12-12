# File URL data migration

`fileurlmigrate` converts existing root-relative `/static/files/...` references to
the persistent `local://...` format. It covers file records, catalogue media,
salesperson avatars, editorial rich text, SEO metadata, marketing HTML and the
homepage gallery JSON stored in `admin_settings`.

The command is read-only unless `--apply` is supplied. Run it from `backend/`:

```powershell
go run ./cmd/fileurlmigrate --env .env
```

Review the per-column counts, back up MySQL independently, and then apply:

```powershell
go run ./cmd/fileurlmigrate --env .env --apply
```

Before committing any update, apply mode writes the original and replacement
values to `backups/file-url-migration-YYYYMMDD-HHMMSS.json`. The backup directory
is excluded from Git because it can contain private editorial content.

The migration is idempotent: subsequent previews report zero rows. Absolute
HTTP(S) URLs and existing `local://`, `oss://` or `cdn://` references are left
unchanged. If a row changes between preview and update, the transaction rolls
back instead of overwriting the newer value.

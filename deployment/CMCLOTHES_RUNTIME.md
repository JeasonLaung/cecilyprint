# Current cmclothes deployment

- Public frontend: https://cmclothes.pages.dev/en/ (Spanish: `/es/`).
- API and administration: https://cmclothes.wtch1.com on 47.107.38.143.
- Application root: `/www/wwwroot/cmclothes.wtch1.com` only.
- Public document root: application root + `/admin-dist` (application environment, database exports and deployment files are outside the public document root).
- API binary: `server`; configuration: `backend.env`; uploaded files: `uploads/`.
- Dedicated service: `cmclothes-api.service`; API port: 17791; Redis database: 12.
- API output: `api.log`, `api-error.log`; site access/error logs also reside in the application root.
- Independent MySQL database and user: `cmclothes`. Imported from the project's local database, with server-compatible UTF-8 collation. Missing Pages and page-path schemas were applied explicitly; startup does not migrate.
- User explicitly approved this site's external Nginx/certificate configuration, process service registration and independent database import. Other server filesystem changes require confirmation.
- The initial `/tmp/cmclothes-deploy` server staging copy and empty `/www/app/cmclothes` directory were removed with explicit approval.
- Pages project: `cmclothes`, Git repository `JeasonLaung/starpleats`, production branch `master`, root `frontend`, command `npm ci && npm run build:cloudflare`, output `dist`.
- One-time setup commits use `[skip ci]` to avoid the inherited server Actions workflow; manual backend deployment was used for this temporary server. Before using that server workflow, configure its environment to this site and review its distinct-host assumptions. Do not use its old Starpleats domain/path defaults for this temporary combined API/admin host.
- Deployment notification destination: `cmclothes-pages-relay`, `https://cmclothes.pages.dev/api/build/cloudflare/webhook`. Only authenticated POST callbacks use this relay; all other management endpoints remain blocked on Pages. The original direct destination is not selected by the notification policy.
- Deploy Hook is encrypted in `admin_settings`. Notification secret is encrypted there too. Access log token is a Pages Secret and matches `EDGE_LOG_TOKEN` in backend configuration. No secret belongs in this document.
- The temporary Pages hostname is the canonical site URL until the final public domain is enabled. Starpleats product branding remains unchanged.
- The unlocalized homepage `/` returns a direct permanent HTTP redirect to `/en/`; the redirect is configured in Astro and included in both the Pages worker and `_redirects`.
- Application updates retain the dedicated service and existing environment. Backend/admin releases and rollback copies are stored under this application's `.releases/` directory. Legal content is published separately from schema changes; startup never migrates or seeds data.

## Database import note

The initial MySQL dump contained local GTID metadata. Its GTID statement ran before an incompatible collation stopped the first import. Subsequent imports removed GTID statements and used compatible collation. A read-only check confirmed server `gtid_mode=OFF` and no replication channel configured; no server replication reset was performed. If replication is configured later, its administrator should account for the imported GTID history.

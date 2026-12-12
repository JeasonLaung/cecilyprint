# Cecilprint Cloudflare Pages

Pages publishes the public Astro site. Existing GitHub Actions still publishes the Go API and Ant Design administration app to the server. Repository settings alone do not prove a live Pages project exists.

## Pages project

In account `e3affa319203d2bb49634ac1567b0274`, create a **Pages** project named `cecilprint`, connect `JeasonLaung/cecilyprint`, production branch `main`, root `frontend`, output `dist`, build command `npm ci && npm run build:cloudflare`.

Configure production build variables (and preview variables if needed):

| Variable | Value |
| --- | --- |
| NODE_VERSION | 24 |
| SKIP_DEPENDENCY_INSTALL | 1 |
| PUBLIC_SITE_URL | https://cecilprint.pages.dev |
| BUILD_API_BASE | https://cmclothes.wtch1.com |
| CLOUDFLARE_BACKEND_ORIGIN | https://cmclothes.wtch1.com |
| CLOUDFLARE_ACCESS_LOGGING | false initially |
| EDGE_LOG_SOURCE_NAME | cloudflare-cecilprint |

Leave `PUBLIC_API_BASE` empty. The Pages Worker forwards `/api/public/*` and `/static/files/*` to the API origin; the authenticated POST deployment callback is also relayed; other management API paths return 404. API origin must differ from the Pages website and must be reachable with populated catalogue/content during Astro builds. Add custom domains after the first successful deployment, following DNS instructions supplied by Pages.

## Publication and deployment callbacks

1. Deploy API/admin changes using the existing server workflow. Apply only the appended Pages schema block in `backend/update.sql` manually. No migration or seeding runs at startup.
2. Create a production Deploy Hook for `main` in Pages Settings → Builds → Deploy hooks.
3. In administration → 构建发布 → 配置, choose Cloudflare Pages, enter the hook URL, project `cecilprint`, and a random 32–256 character notification secret. Credentials persist encrypted using the existing application encryption key.
4. In Cloudflare Notifications, create a Webhook destination `https://cecilprint.pages.dev/api/build/cloudflare/webhook` with the same secret. Configure a Pages deployment alert for this project's production deployment started/succeeded/failed events available to the account. The receiver checks the secret, project and environment; save-and-test messages are supported.
5. Trigger a frontend build in administration. It first shows “云构建已触发”; authenticated callbacks update running/completed/failed status and SSE event logs. Duplicate or delayed notifications cannot reverse a completed status. Full build logs, remote cancellation and rollback remain in Pages. Existing server builds and schedules remain; scheduled frontend builds use the selected publication mode.

## Edge access callbacks

1. In SEO access log sources, add type Cloudflare Pages, name `cloudflare-cecilprint`, host `cecilprint.pages.dev`, and enable the desired crawler/traffic collectors.
2. Set the same random `EDGE_LOG_TOKEN` (32+ characters) in the backend environment and as a Pages secret. Restart the backend. Set Pages/build variables `EDGE_LOG_SOURCE_NAME=cloudflare-cecilprint` and `CLOUDFLARE_ACCESS_LOGGING=true`, set `CLOUDFLARE_ACCESS_LOGGING="true"` in `frontend/wrangler.toml` as well, then rebuild to update `_routes.json`.
3. Worker sends authenticated batches to `https://cmclothes.wtch1.com/api/ingest/edge-access`. Check recent receive time in the source dialog. Event hashes deduplicate retries; client addresses are hashed before storage. Direct delivery is best effort.
4. For queue-backed retries, create `cecilprint-access` and `cecilprint-access-dlq`, uncomment the `ACCESS_LOG_QUEUE` producer in `frontend/wrangler.toml`, deploy the consumer with `frontend/cloudflare/log-consumer.wrangler.toml`, and configure its `EDGE_LOG_TOKEN` secret. Consumer acknowledges only successful ingestion and retries failures.

The deployment callback is relayed from its exact Pages path to the API domain and still requires the shared verification secret. Edge ingestion is called directly on the API domain and is excluded from the public proxy. These cover this Pages deployment workflow and access events, not unrelated Cloudflare products. Keep tokens and hook URLs out of Git and public frontend variables.

## Verification

Run `go test ./internal/handlers ./internal/seomonitor ./internal/routes` in `backend`, `npm run build` in `backend/web`, and `npm run test:cloudflare` in `frontend`. Build against a reachable populated API; verify English/Spanish pages, SEO URLs, contact forms and uploaded images. Confirm a real deployment notification and edge access record before considering production connected.

## Repository migration status

Source: JeasonLaung/starpleats at 3d9c8441e8e7ba44b8ffb48dca256d9bc0ead028. Destination: JeasonLaung/cecilyprint, branch main. Pages project: cecilprint.

The API origin remains https://cmclothes.wtch1.com until a dedicated backend is supplied. Site content and administration deployment remain inherited from Starpleats. Access logging is disabled until a separate receiver source and secrets are configured. Do not reuse the original server deployment secrets in this repository without configuring a dedicated target.

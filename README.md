# Starpleats

A wholesale site with a reused Go/Ant Design administration backend and an Astro public frontend. The administration navigation retains the source project's system, content, build, email and operations modules. Product management has two entries: **商品类目** and **商品**. Product parameters can be global or scoped to one category, with separate values for the same parameter in different categories. Products include MOQ, price, units, lead time, packaging, Incoterm and English/Spanish content.

## Setup

1. Create an empty MySQL database. Apply `backend/schema-base.sql`, then `backend/update.sql` manually, in that order. Startup does not create or alter tables.
2. Copy `backend/.env.example` to `backend/.env` and set database, Redis, JWT, encryption, CORS and deployment values. On an existing installation, rename `SEO_CRED_AES_KEY` to `APP_ENCRYPTION_KEY` without changing its value so saved secrets remain readable. Configure the actual public domain as `seo.site_url` in the admin panel before publishing; backend-managed frontend builds read it from the database. Configure email delivery in the admin Email Settings page, either directly or by selecting an enabled mailbox from the Site Mailboxes page. The checked-in Starpleats URL is only a frontend build default.
3. Sign in with an active account in the `users` table. The login API verifies that account's bcrypt password and loads its roles from `user_roles`. On a fresh empty database, provision the first administrator account and its role through a separate manual database procedure before signing in; server startup does not create accounts.
4. Run `./start.sh` on macOS/Linux or `start.bat` on Windows from the project root. Each installs missing npm dependencies, builds the Go server, stops previous listeners on ports 8070/5900/4900, and starts all three development services. Use `./start.sh status` / `./start.sh stop` or `start.bat status` / `start.bat stop` to manage them. Service and installation logs are saved in `logs/`.
5. Set `BUILD_*` and `DEPLOY_*` paths in `backend/.env` for this project's `frontend`, `frontend/dist`, `backend/web`, and `backend/web/dist` directories and your deployment directories. Admin build configuration changes currently apply only to the running process. The copied build manager runs `npm ci` in an isolated directory before building.

The frontend builds static English and Spanish pages. Published product and editorial detail pages, plus sitemap entries, are generated at build time from `/api/public/catalog/products` and `/api/public/content/{blog,knowledge}`; build again after publishing changes. `BUILD_API_BASE` selects the backend for static builds. The About page uses the existing English and Spanish project copy until a published About entry is available. The contact form submits to `/api/public/inquiries`. Set the real site domain before launch.

Both `/sitemap.xml` and `/sitemap-index.xml` serve an XML index pointing to `sitemap-product.xml`, `sitemap-category.xml`, `sitemap-blog.xml`, `sitemap-knowledge.xml`, and `sitemap-pages.xml`. Product, blog and knowledge listing pages live alongside their detail pages; general and published legal pages live in the pages sitemap. Entries use the same canonical paths and available English/Spanish alternates as the public pages. `robots.txt` advertises `/sitemap-index.xml`.

Before publishing an installation that still contains the inherited phone samples, manually run the final iPhone cleanup block in `backend/update.sql` (or the entire file for a fresh database), then rebuild the frontend. This disables sample categories and products without deleting them. Check that the generated sitemap and product pages contain only Starpleats catalogue items. Admin builds and rollbacks now validate a complete release before activating it; replacement of an existing live directory requires Linux for atomic exchange.

## Checks

- `cd backend && go test ./...`
- `cd backend/web && npm ci && npm run build`
- `cd frontend && npm ci && npm run build`

## Deployment

生产部署不使用 Docker：`master` push 后 GitHub Actions 将 Go API 与管理后台以 native 方式发布到宝塔服务器（Supervisor 守护 + Nginx 托管），前台 Astro 由 Cloudflare Pages 构建发布。完整流程、目录布局与 GitHub 环境配置见 [deployment/README.md](deployment/README.md)。后台仍记录每次发布并负责校验、发布与回滚。

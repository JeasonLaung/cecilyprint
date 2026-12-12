# 部署体系（native + Cloudflare Pages）

`master` push 后 GitHub Actions 自动构建并完成原生部署：Go 后端由宝塔官方 Supervisor 插件守护，管理后台静态目录与 API 域名由宝塔 Nginx 直接托管；前台 Astro 站点由 Cloudflare Pages 独立构建发布，不落在本服务器。项目不使用 Docker/Compose（相关链路已从仓库删除）；首次 native 部署会自动停用并接管遗留的 Compose 容器（若有）。

## 执行流程

```text
push master → .github/workflows/deploy-backend.yml
  → deployment/tests 契约测试
  → go test / go build（linux amd64 单二进制 server）
  → backend/web npm ci + build（管理后台 dist）
  （前台不在 Actions 构建：astro build 需要构建期访问后端 /api/public，由 Pages 对着线上 API 构建）
  → package_native.py 打包 release.tar.gz（含 SHA-256 manifest）
  → remote_native.py 经 SSH 上传 deployment/*.py + vhost 模板 + 产物 + DEPLOY_ENV/TLS
  → 服务器 /www/server/panel/pyenv/bin/python native_install.py
      解包校验 → 备份 → 切 current 软链 → Supervisor 发布 → 健康检查 → baota.py 发布 vhost
      任一步失败：恢复软链/配置/证书/vhost/site.db，并重启旧进程
  → dns.cutover（可选，仅切换 api/admin 记录；Pages 域名不切）
```

## 服务器目录布局（`DEPLOY_PATH`，默认 `/www/app/starpleats`）

| 路径 | 用途 |
| --- | --- |
| `current` | 指向 `data/releases/native-<commit>-<ts>` 的软链（server 二进制、native_run.py、admin-dist） |
| `data/admin` | 管理后台静态目录软链（宝塔 Nginx 站点根） |
| `data/releases` | 历史版本与部署锁 `data/.deploy.lock` |
| `data/uploads`、`data/mail-archive` | 持久数据（FILE_PICKER_ROOT / MAIL_ARCHIVE_DIR 自动指向此处） |
| `backend.env` | 生产环境变量；首次由 `DEPLOY_ENV` Secret 落盘，之后以服务器文件为准 |
| `native.env` | 安装器生成的运行时环境（APP_PORT 等绝对路径由部署管理，勿手改） |
| `config.json`、`.current-native` | 部署配置快照与当前版本指针 |
| `backups/` | 每次发布的回滚备份（env、supervisor、vhost、site.db、证书） |

## GitHub `prod` 环境配置

Secrets：`DEPLOY_HOST`、`DEPLOY_USER`、`DEPLOY_PORT`、`DEPLOY_SSH_KEY`、`DEPLOY_KNOWN_HOSTS`、`DEPLOY_ENV`（首启引导用，见 `backend.env.example`）、`DEPLOY_TLS_BUNDLE`（可选，JSON：`{domain: {fullchain, privkey}}` 的 base64）、`CLOUDFLARE_DNS_API_TOKEN`（可选）。

Variables：`DEPLOY_MODE=baota`（默认）、`DEPLOY_PATH`、`DEPLOY_SITE_DOMAIN`（Pages 域名）、`DEPLOY_WWW_DOMAIN`（可选，独立 www 时配置）、`DEPLOY_ADMIN_DOMAIN`、`DEPLOY_API_DOMAIN`、`DEPLOY_APP_PORT`（默认 17791）、`DEPLOY_ADMIN_PORT`（默认 18081）、`DEPLOY_TLS`、`DEPLOY_PROVISION_HOST_SERVICES`（宝塔模式默认 true：自动建库/账号并准备回环 Redis）、`DEPLOY_MANAGE_DNS`、`DEPLOY_DNS_PROXIED`、`DEPLOY_PUBLIC_IP`。

## 前置条件

1. 服务器已安装宝塔面板、Nginx、MySQL、官方 Supervisor 插件（已启动），面板自带 Python（脚本使用 `/www/server/panel/pyenv/bin/python`）。
2. 数据库已有表结构：本项目启动不做迁移；先导入 `backend/update.sql` 及既有数据（空库会被安装器拒绝）。
3. `DEPLOY_ENV` 至少包含 `MYSQL_DSN`、`JWT_SECRET`（≥16）、`APP_ENCRYPTION_KEY`（恰好 32 字节）；生产环境 `CORS_ALLOWED_ORIGINS` 必须是 HTTPS 来源（至少含管理后台与 Pages 站点域名）。
4. 四个域名 DNS 指向服务器时，`DEPLOY_SITE_DOMAIN`/`DEPLOY_WWW_DOMAIN` 应指向 Cloudflare Pages（代理记录），宝塔仅登记 API/Admin 的 vhost 并把站点域名 origin 置为 `return 404`。

## 前台：Cloudflare Pages

详细配置和验证见 [Cloudflare Pages 接入](CLOUDFLARE_PAGES.md)。前台由 Pages 构建，API 和管理后台仍由现有 Actions 发布到服务器。后台「构建发布」支持保存 Deploy Hook、手动/定时触发云构建，并接收经过密钥验证的部署开始、成功、失败通知。

## 手动操作

```bash
# 本地校验部署脚本契约
python3 -m unittest discover -s deployment/tests -p 'test_*.py'

# 仅切换 DNS（已配置 token 后）
# Actions → Deploy API and admin to server → operation=dns
```

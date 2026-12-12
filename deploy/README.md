# Starpleats 部署

生产部署为纯 native 方案：`master` push 后 GitHub Actions 将 Go API 与管理后台发布到宝塔服务器（官方 Supervisor 插件守护 + 宝塔 Nginx 托管），前台 Astro 由 Cloudflare Pages 构建发布。完整流程、目录布局与 GitHub 环境 Secrets/Variables 清单见 [deployment/README.md](../deployment/README.md)。

使用 `dev` 开发，评审后合入 `master`。部署不执行 SQL、不创建用户：新库先手工导入 `backend/schema-base.sql` 与 `backend/update.sql`，存量库先补齐 `backend/update.sql` 中的待应用变更。

## 本地开发

```bash
./start.sh        # go run 后端(:8070) + vite 管理后台(:5900) + astro dev 前台(:4900)
```

项目不使用 Docker/Compose：Dockerfile、compose*.yaml、Caddyfile 与镜像构建/Compose 发布 workflow 均已从仓库删除（历史内容可从 git 历史找回）。

部署脚本自身的契约测试：`python3 -m unittest discover -s deployment/tests -p 'test_*.py'`。

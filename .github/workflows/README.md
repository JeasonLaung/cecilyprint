# GitHub Actions 文件职责

仓库部署体系与 Secrets/Variables 清单见 [deployment/README.md](../../deployment/README.md)。

| 文件 | 职责 |
| --- | --- |
| `deploy-backend.yml` | 唯一启用的 workflow：`master` push 后自动把 Go API 与管理后台以 native 方式发布到宝塔服务器；也支持手动运行（deploy / dns，可指定 commit）。前台 Astro 由 Cloudflare Pages 独立构建发布，不经由 Actions。 |

旧的镜像构建与 Docker Compose 发布 workflow 已随 Docker 链路删除；历史内容可从 git 历史找回（`docker.yml`、`deploy.yml`）。

所有测试、构建、打包及产物上传成功后才会触达服务器；安装器在健康检查失败时自动回滚旧版本与配置。`cancel-in-progress: false` 保证发布串行、不被新提交打断。

# 部署与独立运行（通知公告）

`notice` 是编译期插件：它没有独立进程，最终会与 `dragzer/system` 宿主一起编译成同一个
`admin-api` / `jobs-runner` 二进制。因此本目录提供「宿主 + 本插件」的最小独立运行方式。

## 一键启动本地全栈

前置条件：Linux 或 WSL2、Docker Engine + Compose、Go、Git、Node/pnpm（宿主 `up.sh` 会构建前端）。

```bash
bash deploy/run.sh
```

执行流程：

1. 克隆 `https://github.com/dragzer/system.git`（默认 `main`）到 `.dragz-host/`；已存在则复用；
2. `git archive` 打包本仓库并调用宿主 `assemble-plugin -zip ... -force` 装配；
3. 调用宿主 `deploy/scripts/up.sh` 启动 postgres / redis / admin-api / jobs-runner / admin-web。

可选环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DRAGZ_HOST_DIR` | `<本仓库>/.dragz-host` | 宿主检出目录 |
| `DRAGZ_SYSTEM_REPO` | `https://github.com/dragzer/system.git` | 宿主仓库地址 |
| `DRAGZ_SYSTEM_REF` | `main` | 宿主分支/标签 |

`run.sh` 的额外参数会透传给宿主 `deploy/scripts/up.sh`，例如只起后端与依赖：

```bash
bash deploy/run.sh --api-only
```

启动后管理后台 <http://127.0.0.1:5279>，API 健康检查 <http://127.0.0.1:5280/api/health>，
默认账号 `admin` / `Dragz123`。首次启动后到「平台管理 → 插件管理 → notice → 启用」启用插件。

## 生产部署

生产环境同样先在宿主源码中装配本插件再构建镜像：

```bash
cd .dragz-host/backend
go run ./cmd/assemble-plugin -repo dragzer/notice
cd ..
bash deploy/k3s/build-and-push.sh --tag vX.Y.Z
bash deploy/k3s/deploy.sh --key /path/to/key.pem
```

镜像、compose、k3s 清单与密钥说明见宿主仓库 [`deploy/README_CN.md`](https://github.com/dragzer/system/blob/main/deploy/README_CN.md)。

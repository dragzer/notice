# 部署与独立运行（通知公告）

[English](../../en/deploy/README.md) | **中文**

`notice` 是编译期插件：它没有独立进程，最终会与 `dragzer/system` 宿主一起装配、编译成同一个
`admin-api` / `jobs-runner` 二进制。因此本目录提供「宿主 + 本插件」的最小独立运行方式。

## 一键启动本地全栈

前置条件：Linux 或 WSL2、Docker Engine + Compose、Go、Git、Node/pnpm（`up.sh` 会构建前端）。

```bash
bash deploy/run.sh
```

执行流程：

1. 克隆（或复用）`https://github.com/dragzer/system.git`（默认 `main`）与
   `https://github.com/dragzer/build.git`（默认 `v0.1.3`）到 `.dragz-work/`；
2. 用 build 仓源码编译 `dzb` CLI；
3. `dzb assemble` 生成 staging 工作区（宿主 + 本插件）；
4. 以该 staging 工作区为 `WORKSPACE_DIR` 调用 build 仓 `deploy/scripts/up.sh`，启动
   postgres / redis / admin-api / jobs-runner / admin-web。

可选环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DRAGZ_WORK_DIR` | `<本仓库>/.dragz-work` | 临时工作目录（宿主/构建仓检出与 staging） |
| `DRAGZ_SYSTEM_REPO` | `https://github.com/dragzer/system.git` | 宿主仓库地址 |
| `DRAGZ_SYSTEM_REF` | `main` | 宿主分支/标签 |
| `DRAGZ_BUILD_REPO` | `https://github.com/dragzer/build.git` | 构建/发布仓地址 |
| `DRAGZ_BUILD_REF` | `v0.1.3` | 构建/发布仓分支/标签 |

`run.sh` 的额外参数会透传给 build 仓 `deploy/scripts/up.sh`，例如只起后端与依赖：

```bash
bash deploy/run.sh --api-only
```

启动后管理后台 <http://127.0.0.1:5279>，API 健康检查 <http://127.0.0.1:5280/api/ready>。
首次启动后到「平台管理 → 插件管理 → notice → 启用」启用插件。

## 生产部署

生产构建统一走 `dragzer/build` 仓：先装配 staging 工作区，再以该工作区作为构建上下文构建镜像、
打包发布 bundle。装配入口是 `dzb assemble`（不再使用宿主旧脚本）：

```bash
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
WORKSPACE_DIR=/tmp/staging bash /path/to/build/deploy/k3s/build-and-push.sh --tag vX.Y.Z
```

发布、bundle、k3s 清单与密钥说明见 [`dragzer/build`](https://github.com/dragzer/build)
的 `docs/deploy.md` 与 `docs/release.md`。

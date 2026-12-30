# 通知公告插件文档

[English](../../en/docs/README.md) | **中文**

通知公告插件（`notice`）提供面向租户内部的公告发布/定时投放/撤回、站内通知与顶部消息中心（含 WebSocket 实时推送）。

- 插件 ID：`notice`
- 版本：`0.1.0`
- 引擎兼容：`>=1.0.0 <2.0.0`
- 依赖插件：`system`
- 宿主仓库：<https://github.com/dragzer/system>

## 1. 安装

```bash
# 在插件仓库根目录：校验并装配到宿主 staging 工作区
dzb validate -dir . -system /path/to/system
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
cd /tmp/staging/server && go build ./...
```

重新编译并重启 admin-api / jobs-runner 后，用平台超管登录：

1. 打开「平台管理 → 插件管理」（`/platform/plugins`）；
2. 找到 `notice`，点击启用（首次启用会执行插件迁移并同步菜单/权限）；
3. 刷新页面，菜单与页面生效。

## 2. 启用与停用

- 停用后插件路由统一返回 404，菜单隐藏，数据保留；
- 卸载行为由插件 `Meta` 声明（`DropTables` / `NoUninstall`）决定。

## 3. 独立运行与部署

插件编译进宿主二进制，因此「单独运行插件」= 宿主 + 本插件的最小栈：

```bash
bash ../build/deploy/dev-cli/plugin-run.sh notice
```

脚本复用同级 `../system` 与 `../build` 检出，必要时编译 `dzb`
并装配 staging 工作区，再调用 build 仓的 `deploy/scripts/deploy.sh` 启动 postgres / redis /
admin-api / jobs-runner / admin-web。更多参数见 [deploy/README.md](../deploy/README.md)。

## 4. 开发与 CI

- 后端测试：装配进 staging 后在其 `server/` 执行 `go test ./plugins/notice/...`
- 前端测试：在 staging 的 `admin/` 执行 `pnpm exec vitest run src/pages/system/notice`
- CI（`.github/workflows/ci.yml`）：调用 `dragzer/build` 的
  `.github/workflows/plugin-ci.yml`（固定 tag），完成 `validate`、`sqlc generate` 零 diff、
  装配、`go build` / `go vet` / `go test -race`、导入边界检查、前端 typecheck 与插件测试、
  `build/deploy/dev-cli/plugin-run.sh` 语法检查。

## 5. 功能说明

完整功能、接口与配置说明见 [feature.md](feature.md)。

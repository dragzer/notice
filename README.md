# dragzer/notice

[English](docs/en/README.md) | **中文**

dragz 通知公告插件（`notice`，版本 0.1.0）。

- 插件 ID：`notice`
- 名称：通知公告
- 说明：站内通知与公告：发布、定时投放、实时推送与消息中心
- 依赖：`system`（宿主引擎内置）
- 宿主仓库：[dragzer/system](https://github.com/dragzer/system)

## 界面预览

| 通知公告 | 我的消息 |
| --- | --- |
| ![通知公告](images/cn/01-notice-list.png) | ![我的消息](images/cn/02-my-messages.png) |

## 目录

```
manifest.json               插件元数据
server/                    后端插件源码与迁移（含 Go 测试）
admin/pages/             管理端页面（含前端测试）
admin/locales/           中英文文案片段
admin/page-map.json      管理端路由映射
docs/                       插件文档（功能说明、安装与配置）
images/en/ images/cn/       中英文文档截图（admin 截图平铺，同 system 规范）
.github/workflows/ci.yml    插件 CI（调用 dragzer/build 的 plugin-ci.yml）
```

## 安装到宿主

使用 `dragzer/build` 仓的 `dzb` CLI 装配到宿主 staging 工作区：

```bash
dzb validate -dir . -system /path/to/system
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
# 然后编译 /tmp/staging/server、重启服务，并在「平台管理 → 插件管理 → notice → 启用」
```

## 独立运行与部署

插件编译进宿主二进制，因此「单独运行插件」= 宿主 + 本插件的最小栈。在仓库家族工作区（`system/`、`build/` 与本插件仓库同级检出）里用 `build` 仓的 `dev` CLI 启动（zero-copy devgen，无需先 `dzb assemble`）：

```bash
cd ../build
go build -o bin/dev ./cmd/dev          # 需要 PATH 中有 air：go install github.com/air-verse/air@v1.61.7
./bin/dev up --plugin notice all        # 首次：起 postgres/redis + 迁移 + 渲染配置 + 全部服务
./bin/dev up --plugin notice            # 日常：只起服务（Go 由 air、前端由 Vite 热重载）
```

（Windows 下可执行文件为 `bin/dev.exe`。）不带 `--plugin` 时默认装载工作区下全部已发现插件（`system` 始终包含）；`--plugin` 只缩小本次运行范围，不会写入配置。启动后用平台超管登录「平台管理 → 插件管理」启用插件；日志在 `build/.dev/logs/`（`./bin/dev logs -f` 跟踪，`./bin/dev status` 查看状态）。生产部署见 [deploy/README.md](docs/zh/deploy/README.md)。

## 许可证

MIT，见 [LICENSE](LICENSE)。

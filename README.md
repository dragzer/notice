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
deploy/                     独立运行/部署脚本
.github/workflows/ci.yml    插件 CI（调用 dragzer/build 的 plugin-ci.yml）
```

## 安装到宿主

使用 `dragzer/build` 仓的 `dzb` CLI 装配到宿主 staging 工作区：

```bash
dzb validate -dir . -system /path/to/system
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
# 然后编译 /tmp/staging/server、重启服务，并在「平台管理 → 插件管理 → notice → 启用」
```

## 独立运行

`build/deploy/dev-cli/plugin-run.sh` 复用同级 `dragzer/system` 与 `dragzer/build` 检出、用 `dzb assemble` 生成 staging 工作区并启动完整本地栈：

```bash
bash ../build/deploy/dev-cli/plugin-run.sh notice
```

详见 [docs/README.md](docs/zh/docs/README.md) 与 [deploy/README.md](docs/zh/deploy/README.md)。

## 许可证

MIT，见 [LICENSE](LICENSE)。

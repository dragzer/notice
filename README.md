# dragz-plugin-notice

dragz 通知公告插件（`notice`，版本 0.1.0）。

- 插件 ID：`notice`
- 名称：通知公告
- 说明：站内通知与公告：发布、定时投放、实时推送与消息中心
- 依赖：`system`
- 管理端页面：`/system/notice/index`（含固定路由 `/system/message/index` 消息中心）

## 目录

```
manifest.json               插件元数据
backend/                    后端插件源码（plugin.go / handlers.go / notify.go / migrations）
frontend/pages/             管理端页面与插件 UI 插槽（自包含）
frontend/locales/           中英文文案片段（pages.notice）
frontend/page-map.json      管理端路由映射（页面 + 消息中心）
```

## 安装

在 dragz 宿主的 `backend/` 目录执行：

```bash
go run ./cmd/assemble-plugin -repo dragzer/dragz-plugin-notice
```

然后按宿主流程重新编译后端、重启服务，并在「平台 → 插件管理」中启用 `notice`。

## 许可证

MIT，见 [LICENSE](LICENSE)。

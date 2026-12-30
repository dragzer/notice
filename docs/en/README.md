# dragzer/notice

**English** | [中文](../zh/README.md)

dragz notice & announcement plugin (`notice`, version 0.1.0).

- Plugin ID: `notice`
- Name: Notices & Announcements
- Description: In-app notices and announcements: publishing, scheduled delivery, real-time push, and the message center
- Depends on: `system` (built into the host engine)
- Host repository: [dragzer/system](https://github.com/dragzer/system)

## Preview

| Notices | My Messages |
| --- | --- |
| ![Notices](../../images/en/01-notice-list.png) | ![My Messages](../../images/en/02-my-messages.png) |

## Layout

```
manifest.json               plugin metadata
server/                    backend plugin sources and migrations (incl. Go tests)
admin/pages/             admin pages (incl. frontend tests)
admin/locales/           zh/en locale fragments
admin/page-map.json      admin route mapping
docs/                       bilingual docs under docs/zh/ and docs/en/
images/en/ images/cn/       zh/en documentation screenshots (admin shots flat, same convention as system)
deploy/                     standalone run/deploy scripts
.github/workflows/ci.yml    plugin CI (calls dragzer/build's plugin-ci.yml)
```

## Install into the host

Use the `dzb` CLI from `dragzer/build` to assemble into a host staging workspace:

```bash
dzb validate -dir . -system /path/to/system
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
# Then build /tmp/staging/server, restart the services, and enable
# "Platform Admin → Plugin Management → notice → Enable"
```

## Standalone run

`build/deploy/dev-cli/plugin-run.sh` reuses the sibling `dragzer/system` and `dragzer/build` checkouts, builds a staging workspace with `dzb assemble`, and starts the full local stack:

```bash
bash ../build/deploy/dev-cli/plugin-run.sh notice
```

See [docs/README.md](../zh/docs/README.md) and [deploy/README.md](../zh/deploy/README.md) (Chinese; English translations to follow).

## License

MIT, see [LICENSE](../../LICENSE).

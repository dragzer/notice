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

## Standalone run and deployment

The plugin is compiled into the host binary, so "running the plugin alone" means the minimal stack of host + this plugin. From the repository-family workspace (`system/`, `build/` and this plugin checkout side by side), start it through the `build` repository's `dev` CLI (zero-copy devgen, no prior `dzb assemble`):

```bash
cd ../build
go build -o bin/dev ./cmd/dev          # requires air on PATH: go install github.com/air-verse/air@v1.61.7
./bin/dev up --plugin notice all        # first run: postgres/redis + migrations + rendered config + all services
./bin/dev up --plugin notice            # daily: services only (air / Vite hot reload)
```

(On Windows the binary is `bin/dev.exe`.) Without `--plugin` every discovered plugin in the workspace is loaded (`system` is always included); `--plugin` only narrows this run and is not persisted. After startup, log in as the platform super admin and enable the plugin under Platform Admin → Plugin Management; logs live in `build/.dev/logs/` (`./bin/dev logs -f`, `./bin/dev status`). Production deployment: [deploy/README.md](deploy/README.md).

## License

MIT, see [LICENSE](../../LICENSE).

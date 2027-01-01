# Notice & announcement plugin docs

**English** | [中文](../../zh/docs/README.md)

The `notice` plugin provides tenant-scoped announcement publishing / scheduled delivery / recall, in-app notifications, and a top-bar message center with WebSocket real-time push.

- Plugin ID: `notice`
- Version: `0.1.0`
- Engine compatibility: `>=1.0.0 <2.0.0`
- Depends on: `system`
- Host repository: <https://github.com/dragzer/system>

## 1. Installation

```bash
# From the plugin repo root: validate and assemble into a host staging workspace
dzb validate -dir . -system /path/to/system
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
cd /tmp/staging/server && go build ./...
```

After rebuilding and restarting `admin-api` / `jobs-runner`, log in as the platform super admin:

1. Open **Platform Admin → Plugin Management** (`/platform/plugins`);
2. Find `notice` and click Enable (the first enable runs plugin migrations and syncs menus/permissions);
3. Refresh the page for menus and pages to take effect.

## 2. Enable and disable

- Once disabled, plugin routes return 404 uniformly, menus are hidden, and data is retained;
- Uninstall behavior is declared by the plugin `Meta` (`DropTables` / `NoUninstall`).

## 3. Standalone run and deployment

The plugin is compiled into the host binary, so "running the plugin alone" means the minimal stack of host + this plugin. From the repository-family workspace (`system/`, `build/` and this plugin checkout side by side), start it through the `build` repository's `dev` CLI (zero-copy devgen, no prior `dzb assemble`):

```bash
cd ../build
go build -o bin/dev ./cmd/dev          # requires air on PATH: go install github.com/air-verse/air@v1.61.7
./bin/dev up --plugin notice all        # first run: postgres/redis + migrations + rendered config + all services
./bin/dev up --plugin notice            # daily: services only (air / Vite hot reload)
```

(On Windows the binary is `bin/dev.exe`.) Without `--plugin` every discovered plugin in the workspace is loaded (`system` is always included); `--plugin` only narrows this run and is not persisted. After startup, log in as the platform super admin and enable the plugin under Platform Admin → Plugin Management; logs live in `build/.dev/logs/` (`./bin/dev logs -f`, `./bin/dev status`). Production deployment: [deploy/README.md](../deploy/README.md).


## 4. Development and CI

- Backend tests: after assembling into staging, run `go test ./plugins/notice/...` in its `server/`;
- Frontend tests: run `pnpm exec vitest run src/pages/system/notice` in staging's `admin/`;
- CI (`.github/workflows/ci.yml`): calls `dragzer/build`'s `.github/workflows/plugin-ci.yml` (pinned tag) to run `validate`, zero-diff `sqlc generate`, assembly with plugin tests, import boundary checks, `go build` / `go vet` / `go test -race` (plugin packages and menu/permission locale coverage), and frontend typecheck / i18n key check / Vitest plugin tests.

## 5. Feature reference

Full features, APIs, and configuration are described in [feature.md](feature.md).

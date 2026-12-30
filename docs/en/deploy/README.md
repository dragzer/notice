# Deployment and standalone run (notice & announcements)

**English** | [中文](../../zh/deploy/README.md)

`notice` is a compile-time plugin: it has no separate process and is assembled and compiled together with the `dragzer/system` host into the same `admin-api` / `jobs-runner` binaries. This guide covers the minimal "host + this plugin" standalone setup.

## One-click local full stack

Prerequisites: sibling checkouts of `dragzer/system` and `dragzer/build`, plus Linux/WSL2, Docker Engine + Compose, Go, and Node/pnpm (image builds compile the frontend).

```bash
bash ../build/deploy/dev-cli/plugin-run.sh notice
```

Execution flow:

1. Reuse the sibling `../system` and `../build` checkouts (overridable via environment variables);
2. Reuse `build/bin/dzb[.exe]`, or build the `dzb` CLI from the build checkout when missing;
3. Run `dzb assemble` to produce a staging workspace (host + this plugin + build deploy assets);
4. Call `build/deploy/scripts/deploy.sh` with that staging workspace as `WORKSPACE_DIR`, starting
   postgres / redis / admin-api / jobs-runner / admin-web.

Optional environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `DRAGZ_WORK_DIR` | `<this repo>/.dragz-work` | staging scratch directory |
| `STACK_ROOT` / `DRAGZ_SYSTEM_DIR` | `../system` | system host checkout |
| `DRAGZ_BUILD_DIR` | `../build` | build checkout |
| `DRAGZ_DZB_BIN` | `build/bin/dzb[.exe]` or auto-built | dzb binary path |

Extra arguments to `plugin-run.sh` are forwarded to `build/deploy/scripts/deploy.sh`, for example to start without rebuilding images:

```bash
bash ../build/deploy/dev-cli/plugin-run.sh notice --no-build
```
## Production deployment

Production builds go through `dragzer/build`: assemble a staging workspace first, then use it as the Docker build context for images and release bundles. The assembly entry point is `dzb assemble` (the host's legacy scripts are no longer used):

```bash
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
WORKSPACE_DIR=/tmp/staging bash /path/to/build/deploy/scripts/deploy.sh --prod --tag vX.Y.Z
```

For release, bundle, k3s manifests, and secrets, see `docs/deploy.md` and `docs/release.md` in [`dragzer/build`](https://github.com/dragzer/build).

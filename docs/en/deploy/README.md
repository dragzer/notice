# Deployment and standalone run (notice & announcements)

**English** | [中文](../../zh/deploy/README.md)

`notice` is a compile-time plugin: it has no separate process and is assembled and compiled together with the `dragzer/system` host into the same `admin-api` / `jobs-runner` binaries. This guide covers the minimal "host + this plugin" standalone setup.

## One-click local full stack

Prerequisites: Linux or WSL2, Docker Engine + Compose, Go, Git, Node/pnpm (`up.sh` builds the frontend).

```bash
bash deploy/run.sh
```

Execution flow:

1. Clone (or reuse) `https://github.com/dragzer/system.git` (default `main`) and `https://github.com/dragzer/build.git` (default `v0.1.3`) into `.dragz-work/`;
2. Build the `dzb` CLI from the build checkout;
3. Run `dzb assemble` to produce a staging workspace (host + this plugin);
4. Call the build repo's `deploy/scripts/up.sh` with that staging workspace as `WORKSPACE_DIR`, starting postgres / redis / admin-api / jobs-runner / admin-web.

Optional environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `DRAGZ_WORK_DIR` | `<this repo>/.dragz-work` | Temporary workspace (host/build checkouts and staging) |
| `DRAGZ_SYSTEM_REPO` | `https://github.com/dragzer/system.git` | Host repository URL |
| `DRAGZ_SYSTEM_REF` | `main` | Host branch/tag |
| `DRAGZ_BUILD_REPO` | `https://github.com/dragzer/build.git` | Build/release repository URL |
| `DRAGZ_BUILD_REF` | `v0.1.3` | Build/release branch/tag |

Extra arguments to `run.sh` are forwarded to the build repo's `deploy/scripts/up.sh`, for example to start only the backend and its dependencies:

```bash
bash deploy/run.sh --api-only
```

After startup, the admin console is at <http://127.0.0.1:5279> and the API health check at <http://127.0.0.1:5280/api/ready>. On first startup, enable the plugin at **Platform Admin → Plugin Management → notice → Enable**.

## Production deployment

Production builds go through `dragzer/build`: assemble a staging workspace first, then use it as the Docker build context for images and release bundles. The assembly entry point is `dzb assemble` (the host's legacy scripts are no longer used):

```bash
dzb assemble -workspace /tmp/staging -system /path/to/system -dir . -force
WORKSPACE_DIR=/tmp/staging bash /path/to/build/deploy/k3s/build-and-push.sh --tag vX.Y.Z
```

For release, bundle, k3s manifests, and secrets, see `docs/deploy.md` and `docs/release.md` in [`dragzer/build`](https://github.com/dragzer/build).

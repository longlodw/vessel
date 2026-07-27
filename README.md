# Vessel

SSH-based access to isolated development workspaces. Users connect with
`ssh <workspace>@host`; the SSH public key identifies the person and the SSH
username selects which of their workspaces to open. Vessel is the control plane
that authenticates keys and hands ContainerSSH the container configuration —
see [`docs/design.md`](docs/design.md).

The `vessel` binary is a single, cgo-free Go program that runs on Linux, macOS,
Windows, and FreeBSD. Workspace containers are always Linux (via Podman).

## Install

### With Go (any platform)

```bash
go install github.com/longlodw/vessel/cmd/vessel@latest
```

Installs `vessel` into `$(go env GOBIN)` (or `$(go env GOPATH)/bin`). Use
`@latest` for the newest release, or pin a version like `@v0.1.0`.

### Prebuilt binaries (no Go needed)

Download the archive for your OS/arch from the
[Releases](https://github.com/longlodw/vessel/releases) page, extract it, and
put `vessel` (or `vessel.exe`) on your `PATH`. Verify with `checksums.txt`.

### From source

```bash
git clone https://github.com/longlodw/vessel
cd vessel
CGO_ENABLED=0 go build -o bin/vessel ./cmd/vessel   # or: ./scripts/build.sh
```

Check your install:

```bash
vessel --version
```

## Quick start

```bash
vessel user create alice
vessel user key add alice ~/.ssh/id_ed25519.pub
vessel workspace create alice rust --image vessel/rust:latest
vessel serve --addr 127.0.0.1:8080
```

By default state lives in a platform-specific data directory
(`~/.config/vessel`, `~/Library/Application Support/vessel`, or
`%AppData%\vessel`); override with `--data-dir` or `VESSEL_DATA_DIR`.

## Deploying

For a full single-host deployment (ContainerSSH + Podman + service supervision
on Linux/macOS/Windows), see [`deploy/README.md`](deploy/README.md).

## License

[MIT](LICENSE) © longlodw

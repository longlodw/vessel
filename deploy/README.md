# Deploying Vessel

Single-host deployment: Vessel (control plane) + ContainerSSH (SSH front door)
+ Podman (container runtime). The **host may be Linux, macOS, or Windows** — the
Vessel binary is cross-platform. Workspace containers are always Linux; on
macOS/Windows Podman runs them in its managed VM (`podman machine`). See
`docs/design.md` → *Platform Support* for the full picture.

The steps below are common to all platforms; **process supervision** is
platform-specific and covered at the end.

## 1. Build

```bash
./scripts/build.sh          # -> bin/vessel  (POSIX shell; Linux/macOS)
```

On any platform you can also build directly (cgo-free, cross-compiles too):

```bash
CGO_ENABLED=0 go build -trimpath -o bin/vessel ./cmd/vessel
# cross-compile, e.g. for a Windows host:
#   GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o bin/vessel.exe ./cmd/vessel
```

## 2. Install the binary

Put `vessel` (or `vessel.exe`) somewhere on `PATH`, e.g.
`/usr/local/bin/vessel` (Linux/macOS) or `C:\Program Files\vessel\vessel.exe`
(Windows).

## 3. Data directory

Vessel stores `vessel.db` and `workspaces/<id>/` under its **data directory**,
resolved as: `--data-dir` flag → `VESSEL_DATA_DIR` env → platform default
(`~/.config/vessel`, `~/Library/Application Support/vessel`, or
`%AppData%\vessel`). Vessel creates it on first use. The service definitions
below set an explicit system path (e.g. `/var/lib/vessel`) so the daemon does
not depend on a per-user default.

## 4. Podman

* **Linux:** `sudo systemctl enable --now podman.socket` →
  `unix:///run/podman/podman.sock`.
* **macOS / Windows:** `podman machine init && podman machine start`, then read
  the socket with
  `podman machine inspect --format '{{.ConnectionInfo.PodmanSocket.Path}}'`.

Put the resulting socket into the `docker` backend in
`deploy/containerssh/config.yaml`.

## 5. ContainerSSH config + host keys

Install `deploy/containerssh/config.yaml` (heavily commented; targets the
ContainerSSH 0.5.x shape) and generate SSH host keys next to it. It points
ContainerSSH at Vessel's two webhooks (`http://127.0.0.1:8080/pubkey` and
`/config`, pubkey-only auth). Install the `containerssh` binary separately
(https://containerssh.io/).

## 6. Supervise the two processes

`vessel serve` and `containerssh` are long-running; run them under your
platform's service manager (start Vessel first so its webhooks are up):

### Linux — systemd

```bash
sudo cp deploy/systemd/vessel.service deploy/systemd/containerssh.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now vessel.service containerssh.service
systemctl status vessel.service containerssh.service
```

The provided `vessel.service` uses `DynamicUser=yes` + `StateDirectory=vessel`
(creates/owns `/var/lib/vessel`) and is hardened; see its header comments.

### macOS — launchd

```bash
sudo mkdir -p /usr/local/var/vessel /usr/local/var/log
sudo cp deploy/launchd/com.vessel.vessel.plist /Library/LaunchDaemons/
sudo cp deploy/launchd/com.vessel.containerssh.plist /Library/LaunchDaemons/
sudo launchctl load -w /Library/LaunchDaemons/com.vessel.vessel.plist
sudo launchctl load -w /Library/LaunchDaemons/com.vessel.containerssh.plist
```

### Windows — service (NSSM)

From an elevated PowerShell prompt, with `nssm.exe` (https://nssm.cc/) on
`PATH`:

```powershell
deploy\windows\install-services.ps1
nssm start vessel
nssm start containerssh
```

The script installs both as auto-start services (ContainerSSH depends on
Vessel), storing data under `%ProgramData%\vessel`.

## 7. Verify Vessel

Vessel listens only on `127.0.0.1:8080` and exposes exactly two webhooks
(`POST /pubkey`, `POST /config`) consumed by ContainerSSH — it is not a public
API.

## 8. Admin onboarding

All admin operations go through the same `vessel` binary against the same data
directory. (Prefix with `sudo` on Linux/macOS if the data dir is
system-owned.)

```bash
vessel user create alice
vessel user key add alice /path/to/alice_id_ed25519.pub
vessel workspace create alice rust --image vessel/rust:latest

vessel user list
vessel user key list alice
vessel workspace list alice
```

Identity comes from the SSH **key**, not the SSH username. Workspace storage
lives at `<data-dir>/workspaces/<workspace-id>` and is bind-mounted into the
container at `/workspace` per the config webhook response.

## 9. Connecting as a user

The SSH **username is the workspace name**, not the person:

```bash
ssh rust@<host> -p 2222
```

(Port 2222 per `deploy/containerssh/config.yaml`'s `ssh.listen`; front it with a
firewall/NAT rule to expose port 22 if desired.) If alice's key isn't
registered, or `rust` isn't a workspace she owns, the connection is rejected.

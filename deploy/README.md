# Deploying Vessel

Single-host deployment: Vessel (control plane) + ContainerSSH (SSH front
door) + Podman (container runtime), managed by systemd. See
`docs/design.md` for the full design.

## 1. Build

```bash
./scripts/build.sh
# -> bin/vessel
```

(If the script isn't executable, run `chmod +x scripts/build.sh` once, or
invoke it as `sh scripts/build.sh`.)

## 2. Install the binary

```bash
sudo install -m 0755 bin/vessel /usr/local/bin/vessel
```

## 3. Create the data directory

```bash
sudo mkdir -p /var/lib/vessel
```

(If you use the provided `vessel.service` as-is, `StateDirectory=vessel`
plus `DynamicUser=yes` creates and owns this directory for you — this manual
step is a no-op in that case, but is required if you switch to a static
service user.)

## 4. Install the systemd units

```bash
sudo cp deploy/systemd/vessel.service /etc/systemd/system/
sudo cp deploy/systemd/containerssh.service /etc/systemd/system/
sudo systemctl daemon-reload
```

## 5. Install Podman and enable its API socket

```bash
sudo systemctl enable --now podman.socket
```

This exposes the Docker-API-compatible socket at
`/run/podman/podman.sock`, which ContainerSSH's `docker` backend targets
(see `deploy/containerssh/config.yaml`). Adjust the socket path in that file
if your Podman install differs (e.g. rootless).

## 6. Install the ContainerSSH config and generate host keys

```bash
sudo mkdir -p /etc/containerssh/host_keys
sudo cp deploy/containerssh/config.yaml /etc/containerssh/config.yaml

sudo ssh-keygen -t ed25519 -f /etc/containerssh/host_keys/ssh_host_ed25519_key -N ""
sudo ssh-keygen -t rsa -b 4096 -f /etc/containerssh/host_keys/ssh_host_rsa_key -N ""
```

`deploy/containerssh/config.yaml` is heavily commented — it targets the
ContainerSSH 0.5.x config shape and calls out exactly which values are
vessel-integration-critical (the two webhook URLs, pubkey-only auth, the
Podman socket path) versus illustrative defaults you may need to adjust for
your installed ContainerSSH version. Install the `containerssh` binary
separately (see https://containerssh.io/) so it's on `PATH` as
`/usr/local/bin/containerssh`, matching `containerssh.service`.

## 7. Enable and start both services

```bash
sudo systemctl enable --now vessel.service
sudo systemctl enable --now containerssh.service

systemctl status vessel.service containerssh.service
```

Vessel listens only on `127.0.0.1:8080` and exposes exactly two webhooks
(`POST /pubkey`, `POST /config`) consumed by ContainerSSH — it is not a
public API.

## 8. Admin onboarding

All admin operations go through the same `vessel` binary, against the same
database (`--db /var/lib/vessel/vessel.db`, the default):

```bash
# Create a user (identity, not an SSH login name)
sudo vessel user create alice

# Register alice's SSH public key (identity comes from the key, not the
# SSH username used to connect)
sudo vessel user key add alice /path/to/alice_id_ed25519.pub

# Create a workspace owned by alice; the container image to use is
# specified explicitly
sudo vessel workspace create alice rust --image vessel/rust:latest

# Inspect state
sudo vessel user list
sudo vessel user key list alice
sudo vessel workspace list alice
```

Workspace storage lives at `/var/lib/vessel/workspaces/<workspace-id>` and
is bind-mounted into the container at `/workspace` per the config webhook
response.

## 9. Connecting as a user

The SSH **username is the workspace name**, not the person — identity comes
from the SSH key alone. Given the example above, alice connects to her
`rust` workspace with:

```bash
ssh rust@<host> -p 2222
```

(Port 2222 per `deploy/containerssh/config.yaml`'s `ssh.listen`; front it
with a firewall/NAT rule to expose it as the standard port 22 if desired.)

If alice's key isn't registered, or `rust` isn't a workspace she owns, the
connection is rejected.

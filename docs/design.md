# Vessel Design Document (MVP)

## Overview

Vessel provides SSH-based access to isolated development workspaces.

Users connect to a workspace using SSH:

```bash
ssh rust@vessel.example.com
```

The SSH username represents the requested workspace.

Vessel maps:

```text
(authenticated user, workspace name)
```

to a workspace definition.

Example:

```text
SSH identity:
    alice

SSH username:
    rust

Resolved workspace:
    alice/rust
```

Vessel provides the configuration required by ContainerSSH to create and start the workspace environment.

---

# Goals

## MVP Goals

* SSH access to development workspaces
* Multiple workspaces per user
* SSH key based user identity
* Persistent workspace storage
* Containerized development environments
* Admin onboarding workflow
* Cross-platform host: the Vessel binary and CLI run on Linux, macOS, and
  Windows (see [Platform Support](#platform-support))
* Support standard SSH functionality:

  * interactive shells
  * command execution
  * port forwarding
  * SSH-based IDE connections

## Non-goals

The MVP does not include:

* multi-host scheduling
* Kubernetes integration
* web UI
* enterprise identity providers
* complex RBAC
* workspace sharing
* custom container orchestration

---

# Platform Support

Vessel is split, by responsibility, into a portable control plane and a
Linux-based runtime:

* **Vessel control plane + CLI** — pure Go, no cgo (`modernc.org/sqlite`). It
  builds and runs on **Linux, macOS, Windows, and FreeBSD**. It only stores
  metadata and speaks HTTP to ContainerSSH, so it imposes no OS requirement of
  its own.
* **Runtime (ContainerSSH + Podman + workspace containers)** — the workspace
  containers are always **Linux** containers. On a Linux host Podman runs them
  natively; on macOS or Windows Podman runs them inside a Linux VM
  (`podman machine`). The *host* OS is therefore free; the *container* OS is
  Linux by design.

Consequences for the design:

* No Linux-specific paths are baked into the binary. The data directory default
  is platform-derived (see [Data Model](#data-model) and
  [Filesystem Layout](#filesystem-layout)).
* Process supervision is platform-specific (see
  [Deployment Model](#deployment-model)): systemd on Linux, launchd on macOS, a
  service wrapper on Windows.
* The workspace storage path returned to ContainerSSH is a host path where
  Podman can bind-mount it. On non-Linux hosts, point `--data-dir` at a location
  the Podman VM can access.

---

# Architecture

```mermaid
flowchart TD
    User[User<br/>ssh rust@vessel.example.com]

    ContainerSSH[ContainerSSH<br/>SSH server]

    Vessel[Vessel<br/>workspace configuration service]

    SQLite[(SQLite<br/>metadata store)]

    Config[Workspace configuration]

    Podman[Podman<br/>container runtime]

    Container[Workspace container]

    User --> ContainerSSH
    ContainerSSH --> Vessel
    Vessel --> SQLite
    Vessel --> Config
    Config --> ContainerSSH
    ContainerSSH --> Podman
    Podman --> Container
```

---

# Components

## ContainerSSH

ContainerSSH is the SSH entry point.

Responsibilities:

* SSH protocol handling
* authentication integration
* session management
* PTY allocation
* port forwarding
* SSH subsystems
* container lifecycle integration

Vessel does not implement SSH.

Vessel does not proxy SSH sessions.

---

## Vessel

Vessel provides the workspace control plane.

Responsibilities:

* manage users
* manage SSH keys
* manage workspace definitions
* authorize workspace access
* provide ContainerSSH configuration
* provide admin operations

Vessel does not directly manage containers.

---

## Podman

Podman is the container runtime used by ContainerSSH.

Responsibilities:

* create containers
* start containers
* manage filesystem isolation
* run development environments

---

# Binary Design

Vessel is distributed as a single binary.

Example:

```bash
vessel serve

vessel user create alice

vessel workspace create alice rust
```

The binary contains multiple commands:

```mermaid
flowchart TD
    Vessel[vessel]

    Serve[serve]
    User[user]
    Workspace[workspace]

    Vessel --> Serve
    Vessel --> User
    Vessel --> Workspace
```

---

# Server Mode

The server mode provides ContainerSSH integration.

Example:

```bash
vessel serve
```

Responsibilities:

* implement the ContainerSSH authentication webhook
* implement the ContainerSSH configuration webhook
* resolve identity from SSH public keys
* authorize workspace access
* return workspace configuration

The server is not a general API server in the MVP. It exposes only the two
ContainerSSH webhooks described below.

---

# ContainerSSH Integration Contract

Vessel integrates with ContainerSSH through two HTTP webhooks. Only key-based
authentication is supported.

The SSH **username is the workspace name**, not the person. Identity comes
solely from the SSH public key.

```text
ssh rust@vessel.example.com
        │
        └── "rust" = workspace name, not user identity
```

## Authentication webhook (pubkey)

ContainerSSH calls this webhook to authenticate the connection.

Request:

```json
{
  "username": "rust",
  "remoteAddress": "127.0.0.1:1234",
  "connectionId": "opaque-connection-id",
  "publicKey": "ssh-ed25519 AAAA..."
}
```

Vessel resolves `publicKey` to a user. Identity is decided by the key alone;
the `username` (workspace) field is **not** used for authentication.

Response (always HTTP 200 — the `success` field carries the result; non-200 is
reserved for server errors):

```json
{
  "success": true,
  "authenticatedUsername": "alice",
  "metadata": {
    "vessel_user_id": { "value": "9f3a1c2e-...", "sensitive": false }
  }
}
```

* `success: true` when the public key is registered to a user.
* `success: false` when the key is unknown.
* `authenticatedUsername` is the resolved Vessel user.
* Resolved facts (user id) are returned as `metadata` so the config webhook can
  reuse them without a second lookup — ContainerSSH echoes this metadata back on
  the config request.

Authentication proves *who* the connection is. It does **not** check workspace
ownership; that is deferred to the config webhook.

## Configuration webhook (config)

ContainerSSH calls this webhook after successful authentication to obtain the
container configuration.

Request:

```json
{
  "username": "rust",
  "authenticatedUsername": "alice",
  "remoteAddress": "127.0.0.1:1234",
  "connectionId": "opaque-connection-id",
  "clientVersion": "SSH-2.0-OpenSSH_9.6",
  "metadata": {
    "vessel_user_id": { "value": "9f3a1c2e-...", "sensitive": false }
  }
}
```

Vessel authorizes and resolves the workspace using both fields:

```text
authorize:  does authenticatedUsername own workspace `username`?
resolve:    (authenticatedUsername, username) → workspace definition → config
```

Response on success:

```json
{
  "config": {
    "docker": {
      "execution": {
        "container": { "image": "vessel/rust:latest" }
      }
    }
  }
}
```

The returned `config` is a partial ContainerSSH configuration selecting the
workspace image and mounting its persistent storage path.

**Denial:** the config response has no `success` flag. If the authenticated user
does not own the requested workspace, Vessel returns a **non-200** status and
ContainerSSH fails the connection. This yields a generic error to the client;
if a clean "permission denied" is preferred, ownership can instead be checked in
the pubkey webhook (returning `success: false`). The MVP authorizes at config
time.

---

# Admin Mode

Administrative operations are performed through the same binary.

Examples:

Create a user:

```bash
vessel user create alice
```

Add an SSH key:

```bash
vessel user key add alice id_ed25519.pub
```

Create a workspace:

```bash
vessel workspace create alice rust --image vessel/rust:latest
```

---

# User Identity Model

Users are identified by SSH public keys.

Example:

```text
User:

alice

SSH key:

ssh-ed25519 AAAA...
```

The SSH key identifies the person.

The SSH username does not identify the person.

---

# Workspace Model

A workspace belongs to a user.

Example:

```text
alice

├── rust
├── python
└── embedded
```

Resolution — how an SSH connection maps to a workspace — is defined by the
ContainerSSH Integration Contract above: the public key resolves to a user, and
the SSH username selects the workspace name.

---

# SSH Flow

User connects:

```bash
ssh rust@vessel.example.com
```

Flow:

```mermaid
sequenceDiagram
    participant User
    participant ContainerSSH
    participant Vessel
    participant Podman

    User->>ContainerSSH: SSH connection<br/>username=rust, publicKey
    ContainerSSH->>Vessel: pubkey webhook<br/>username=rust, publicKey
    Vessel->>Vessel: Resolve publicKey → user (alice)
    Vessel-->>ContainerSSH: success=true<br/>authenticatedUsername=alice
    ContainerSSH->>Vessel: config webhook<br/>username=rust, authenticatedUsername=alice
    Vessel->>Vessel: Authorize alice owns "rust"<br/>resolve workspace config
    Vessel-->>ContainerSSH: Return partial config (image, storage)
    ContainerSSH->>Podman: Create/start container
    ContainerSSH-->>User: Attach SSH session
```

The workspace name is a routing selector.

It is not an authentication identity.

---

# Data Model

SQLite stores durable metadata.

The database lives inside the Vessel data directory, as `<data-dir>/vessel.db`.
The data directory is resolved (highest precedence first) from:

1. the `--data-dir` flag,
2. the `VESSEL_DATA_DIR` environment variable,
3. a platform default derived from the OS user-config directory.

Platform defaults:

```text
Linux     ~/.config/vessel/vessel.db
macOS     ~/Library/Application Support/vessel/vessel.db
Windows   %AppData%\vessel\vessel.db
```

A production Linux daemon overrides this with `--data-dir /var/lib/vessel` (see
[Deployment Model](#deployment-model)). Vessel creates the data directory on
first use.

---

All entities use an immutable UUID primary key. Human-facing names (`username`,
workspace `name`) are mutable attributes with uniqueness constraints, so either
can be renamed as a single-row update without touching foreign keys or the
filesystem.

## Users

```sql
users

id          TEXT PRIMARY KEY   -- uuid
username    TEXT UNIQUE NOT NULL
created_at  TIMESTAMP
```

Example:

```text
id:
9f3a1c2e-...

username:
alice
```

---

## SSH Keys

```sql
ssh_keys

id          TEXT PRIMARY KEY   -- uuid
user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE
public_key  TEXT UNIQUE NOT NULL
created_at  TIMESTAMP
```

The `public_key` is unique across all users — it is the identity presented at
the pubkey webhook and must resolve to exactly one user.

Example:

```text
id:
b71d0af4-...

user_id:
9f3a1c2e-...

public_key:
ssh-ed25519 AAA...
```

---

## Workspaces

```sql
workspaces

id          TEXT PRIMARY KEY   -- uuid
user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE
name        TEXT NOT NULL
image       TEXT NOT NULL
created_at  TIMESTAMP

UNIQUE(user_id, name)
```

The workspace `id` is the on-disk directory name (see Filesystem Layout), so it
never changes. `UNIQUE(user_id, name)` enforces one workspace name per user. The
storage path is derived as `workspaces/<id>` and is not stored.

Example:

```text
id:
c4e5f6a7-...

owner:
alice

name:
rust

image:
vessel/rust:latest
```

---

# Filesystem Layout

Each workspace directory is named by its UUID, so it is stable across user and
workspace renames.

The layout is relative to the resolved data directory (`<data-dir>`, see
[Data Model](#data-model)); it is identical on every platform, only the root
differs:

```text
<data-dir>/                 # e.g. /var/lib/vessel, ~/.config/vessel,
│                           #      or %AppData%\vessel
├── vessel.db
│
└── workspaces/
    │
    ├── c4e5f6a7-.../       # alice/rust
    │
    └── d8b9e0c1-.../       # alice/python
```

Paths are constructed with the platform path separator; the storage path is
derived as `<data-dir>/workspaces/<id>` and is not stored.

The database stores metadata and maps each UUID back to its owner and name
(`vessel workspace list`).

The filesystem stores persistent workspace data.

---

# Container Lifecycle

Container lifecycle is delegated to ContainerSSH.

Workspaces are provisioned explicitly by an admin (`vessel workspace create`).
Connecting to a workspace that does not exist (or that the user does not own) is
rejected — Vessel does not auto-create workspaces in the MVP.

When a user connects:

```mermaid
flowchart TD
    Connect[User connects]

    Exists{Workspace exists<br/>and owned by user?}

    Reject[Reject connection]

    Config[Vessel returns configuration]

    Create[ContainerSSH creates/starts container]

    Shell[User receives shell]

    Connect --> Exists
    Exists -- no --> Reject
    Exists -- yes --> Config
    Config --> Create
    Create --> Shell
```

Vessel does not maintain container state.

---

# Repository Structure

```text
vessel/
├── cmd/
│   └── vessel/
│
├── internal/
│   ├── server/
│   │
│   ├── admin/
│   │
│   ├── workspace/
│   │
│   ├── storage/
│   │
│   └── containerssh/
│
├── deploy/
│   ├── systemd/       # Linux service units
│   │
│   ├── launchd/       # macOS service definitions
│   │
│   ├── windows/       # Windows service setup
│   │
│   └── containerssh/  # ContainerSSH config (all platforms)
│
└── scripts/
```

---

# Internal Packages

## server

ContainerSSH integration.

Responsibilities:

* handle hook requests
* produce container configuration

---

## admin

Administrative operations.

Responsibilities:

* create users
* manage keys
* create workspaces

---

## workspace

Resolution and authorization — the logic behind both ContainerSSH webhooks.

Responsibilities:

* map SSH public keys to users (pubkey webhook)
* workspace lookup by (user, name)
* workspace ownership checks (config webhook authorization)
* produce the workspace configuration

---

## storage

Responsibilities:

* SQLite connection
* schema migrations
* database queries

---

# Deployment Model

Single-host MVP. All components run on one host, which may be **Linux, macOS, or
Windows**. On non-Linux hosts, Podman runs the Linux workspace containers inside
its managed VM (`podman machine`).

```mermaid
flowchart TD
    Host[Single Host<br/>Linux / macOS / Windows]

    ContainerSSH[ContainerSSH]
    Vessel[Vessel]
    SQLite[(SQLite)]
    Podman[Podman<br/>native on Linux,<br/>podman machine VM on macOS/Windows]

    Host --> ContainerSSH
    Host --> Vessel
    Host --> SQLite
    Host --> Podman
```

A platform service manager supervises the two long-running processes
(`vessel serve` and `containerssh`) — starting them on boot and restarting them
on failure:

| Platform | Supervisor | Deploy asset |
| --- | --- | --- |
| Linux | systemd | `deploy/systemd/` |
| macOS | launchd | `deploy/launchd/` |
| Windows | Windows service (NSSM / `sc.exe`) | `deploy/windows/` |

Vessel does not depend on any particular supervisor; these are provided as
ready-to-use examples. See `deploy/README.md`.

---

# Future Extensions

Possible future additions:

* separate vessel-server and vessel-cli binaries
* remote administration API
* PostgreSQL backend
* multiple hosts
* workspace sharing
* quotas
* web management UI

These are intentionally excluded from MVP.


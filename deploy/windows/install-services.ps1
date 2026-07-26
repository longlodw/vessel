<#
.SYNOPSIS
  Install Vessel and ContainerSSH as Windows services.

.DESCRIPTION
  Vessel is a plain console process, so it is supervised with NSSM
  (https://nssm.cc/) — a lightweight service wrapper. `New-Service`/`sc.exe`
  alone cannot host a non-service-aware executable reliably; NSSM handles
  start/stop, restart-on-failure, and log redirection.

  Containers are always Linux: run them via Podman's managed VM.
    podman machine init
    podman machine start
    podman machine inspect --format '{{.ConnectionInfo.PodmanSocket.Path}}'
  Put that socket path (an npipe:// or ssh:// endpoint) into the docker backend
  in deploy\containerssh\config.yaml.

.NOTES
  Run from an elevated (Administrator) PowerShell prompt.
  Requires: nssm.exe on PATH, vessel.exe and containerssh.exe installed.
#>

[CmdletBinding()]
param(
  [string]$VesselExe     = "C:\Program Files\vessel\vessel.exe",
  [string]$ContainerSSH  = "C:\Program Files\containerssh\containerssh.exe",
  [string]$DataDir       = (Join-Path $env:ProgramData "vessel"),
  [string]$ConfigDir     = (Join-Path $env:ProgramData "containerssh"),
  [string]$Addr          = "127.0.0.1:8080"
)

$ErrorActionPreference = "Stop"

if (-not (Get-Command nssm -ErrorAction SilentlyContinue)) {
  throw "nssm.exe not found on PATH. Install NSSM from https://nssm.cc/ first."
}

$LogDir = Join-Path $DataDir "logs"
New-Item -ItemType Directory -Force -Path $DataDir, $ConfigDir, $LogDir | Out-Null

# --- Vessel control plane ---
$db = Join-Path $DataDir "vessel.db"
nssm install vessel $VesselExe serve --addr $Addr --db $db --data-dir $DataDir
nssm set vessel AppStdout (Join-Path $LogDir "vessel.log")
nssm set vessel AppStderr (Join-Path $LogDir "vessel.log")
nssm set vessel Start SERVICE_AUTO_START

# --- ContainerSSH ---
$cfg = Join-Path $ConfigDir "config.yaml"
nssm install containerssh $ContainerSSH --config $cfg
nssm set containerssh AppStdout (Join-Path $LogDir "containerssh.log")
nssm set containerssh AppStderr (Join-Path $LogDir "containerssh.log")
nssm set containerssh Start SERVICE_AUTO_START
nssm set containerssh DependOnService vessel   # start Vessel first

Write-Host "Installed. Start with:  nssm start vessel; nssm start containerssh"
Write-Host "Data dir: $DataDir   Config: $cfg"
Write-Host "Remember to install $cfg and generate SSH host keys before starting."

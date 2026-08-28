# Illumio Operations Console

Illumio Operations Console is a Windows x64 Wails desktop application that combines the Workloader 12.1.9 command suite with a native Illumio monitoring dashboard. Both modules share an encrypted, portable PCE profile vault and can independently select a profile.

## Modules

- **Workloader** preserves the command index, multi-PCE target matrix, dry-run and confirmation safeguards, job queue, terminal output, artifacts, and profile manager from Workloader 12.1.9.
- **Monitoring** runs one background collector while the desktop app is open. It provides VEN health, workload and enforcement posture, tampering, policy metrics, blocked-traffic targets, trends, anomaly history, a read-only workload and policy-object inventory, reconciliation, webhooks, CSV exports, executive narratives, and print/PDF layouts. See the [Inventory API reference](docs/INVENTORY_API_REFERENCE.md) for the official Illumio endpoint mapping.

Monitoring obtains a rolling 24-hour baseline on its first successful collection, then uses five-minute windows. A foreground Workloader job targeting the monitored PCE pauses new monitoring API work until the job completes. No local HTTP server, tray process, or Windows service is used.

## Security and portable data

PCE API secrets and monitoring webhook URLs are encrypted with Windows DPAPI in `data/vault.dat`. Secrets are resolved only inside Go and never cross the Wails boundary. Non-secret profile configuration remains in `data/config/pce.yaml`.

Monitoring data is isolated by normalized profile hash:

```text
data/monitoring/selection.json
data/monitoring/profiles/<profile-hash>/settings.json
data/monitoring/profiles/<profile-hash>/metrics.db
data/logs/monitoring.log
```

The portable `data` directory is compatible with the Workloader Terminal portable format. A copied vault can only be decrypted by the same Windows user on the same Windows installation.

## Development

Requirements: Windows 10/11 x64, Go 1.25.0 or later, Node.js/npm, and Wails v2 dependencies.

```powershell
go test ./...
Set-Location frontend
npm.cmd test
npm.cmd run build
Set-Location ..
go run github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 build -clean -trimpath
```

The release helper creates `release/Illumio-Operations-Console-1.0.0-windows-x64.zip` and bundles a pinned WebView2 Fixed Version runtime. See `packaging/BUILDING.txt`.

## Provenance

- Workloader foundation: Workloader 12.1.9, imported from the authorized local source baseline.
- Monitoring foundation: [ModularDevLabs/IllumioMonitoringDashboard](https://github.com/ModularDevLabs/IllumioMonitoringDashboard), baseline commit `6b9db571e941953476381511d3d6842dd6a8bffd` / tag `v1.2.11`.
- Combined module: `github.com/razorfx9/IllumioOperationsConsole`.

See `PROVENANCE.md`, `packaging/THIRD-PARTY-NOTICES.txt`, and `LICENSE`. The combined project is licensed under Apache License 2.0.

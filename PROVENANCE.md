# Source provenance

## Illumio Operations Console

This repository combines two authorized source baselines into one Apache-2.0 Windows desktop product.

### Workloader

- Source used: `workloader-12.1.9`
- Version: 12.1.9
- Role: application foundation, command implementations, portable profile format, React/Wails shell, and Windows packaging
- Original project: `github.com/brian1917/workloader`
- License: Apache License 2.0

The external source directory used for the import is intentionally not modified by this repository.

### Illumio Monitoring Dashboard

- Original project: `github.com/ModularDevLabs/IllumioMonitoringDashboard`
- Pinned baseline: `6b9db571e941953476381511d3d6842dd6a8bffd`
- Tag: `v1.2.11`
- Role: collector behavior, SQLite monitoring schema, rolling and daily analytics, anomaly and alert logic, reconciliation, and export behavior
- Authorization: incorporated under the project owner's stated authority and released here under Apache License 2.0

The repository retains the original dashboard Git history and configures the original project as the `upstream` remote. Legacy upstream documentation is retained under `monitoring/UPSTREAM_*` for reference.

### Combined desktop work

The Wails lifecycle, shared DPAPI credential resolver, per-profile state isolation, background collector coordination, desktop event surface, native exports, and unified React interface were developed for Illumio Operations Console 1.0.0.

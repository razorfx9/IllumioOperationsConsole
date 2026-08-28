# Illumio Operations Console 1.0.0

This is the first public Windows x64 release of the combined Illumio Operations
Console. The release tag is `operations-console-v1.0.0` because the imported
dashboard history already contains an unrelated upstream `v1.0.0` tag.

## Highlights

- Unified Wails desktop shell with Workloader and Monitoring modules.
- Shared Windows DPAPI-encrypted PCE profile vault with independent Monitoring
  profile selection.
- Background VEN, workload, tampering, policy, and blocked-traffic collection.
- Dashboard, Trends, Executive, Inventory, and Settings monitoring views.
- Read-only workload and policy-object inventory with active/draft policy
  selection and complete asynchronous collections beyond 500 objects.
- Workload inventory fields include name, hostname, labels, IP addresses, OS,
  paired/created timestamp, enforcement mode, and matching label-scoped rule
  sets.
- Desktop-native CSV/narrative exports and print-to-PDF layouts.
- Portable fixed-version WebView2 runtime; no browser-hosting mode, HTTP
  listener, tray process, or Windows service.

## Important notes

- This is an unsigned portable build. Windows SmartScreen can prompt on first
  launch; verify the published SHA-256 checksum before running it.
- Extract the complete ZIP to a writable local folder. Do not move only the
  executable because the fixed WebView2 runtime is bundled beside it.
- The package contains an empty configuration and no PCE profiles, API secrets,
  webhook URLs, monitoring history, logs, or prior settings.
- PCE access is read-only unless the operator deliberately runs a mutating
  Workloader command and passes its confirmation safeguards.

## Verification

The release candidate passed:

- `go test ./...`
- `go test -race ./monitoring`
- `npm.cmd test`
- `npm.cmd run build`
- Wails Windows x64 production build
- clean portable-package inspection and checksum verification

See `checksums.txt` in the GitHub release and inside the extracted ZIP.

ILLUMIO OPERATIONS CONSOLE 1.0.0
Windows 10/11 x64 - unsigned portable edition
============================================================

QUICK START

1. Extract the complete ZIP to a writable folder on a local NTFS drive.
   Example: C:\Tools\Illumio-Operations-Console\
2. Keep IllumioOperationsConsole.exe, runtime\, data\, LICENSES\, and the
   manifest together. Do not move only the EXE.
3. Verify checksums.txt, then run IllumioOperationsConsole.exe.
4. Open CONFIG to add an API-key PCE profile or import an existing pce.yaml.
5. Use WORKLOADER for commands and MONITORING for background telemetry,
   read-only inventory, trends, and executive reporting.

The interface and charts are fully bundled. PCE operations require HTTPS
access to the selected PCE. No inbound HTTP port, service, or tray process is
created.

PORTABLE STORAGE

  data\config\pce.yaml       non-secret PCE and tenant configuration
  data\vault.dat             user-scoped DPAPI encrypted secrets/webhooks
  data\settings.json         interface preferences and last active module
  data\monitoring\           isolated per-profile monitoring history/settings
  data\logs\monitoring.log   monitoring diagnostics
  data\runs\                 Workloader transcripts and artifacts
  data\webview2\             local WebView2 user data

Secrets can only be decrypted by the same Windows user on the same Windows
installation. They are not included in settings JSON, logs, exports, process
arguments, or Wails payloads.

WORKLOADER SAFETY

- Mutating commands start in dry-run mode.
- Live changes require the orange confirmation interlock.
- One worker runs at a time; additional requests remain in the visible queue.
- A job against the monitored PCE pauses new monitoring API work.
- Cancel terminates the worker process tree through a Windows Job Object.

MONITORING BEHAVIOR

- The first successful collection obtains a 24-hour baseline.
- Later cycles use five-minute windows; manual refresh is available.
- The selected profile and history are independent from the Workloader target.
- INVENTORY retrieves workloads and supported policy/admin object collections.
- Workload inventory includes labels, IPs, OS, paired/created time, and matching
  active or draft rule-set scope counts.
- Collection stops when the desktop application exits.
- Removing a profile does not delete its isolated monitoring history.

CHECKSUM VERIFICATION (PowerShell)

  Get-FileHash .\IllumioOperationsConsole.exe -Algorithm SHA256

This build is unsigned and Windows may display SmartScreen. Verify the supplied
checksum before choosing More info > Run anyway.

LICENSES AND NOTICES

The combined application is licensed under Apache License 2.0. See LICENSES\
Illumio-Operations-Console-Apache-2.0.txt and THIRD-PARTY-NOTICES.txt.

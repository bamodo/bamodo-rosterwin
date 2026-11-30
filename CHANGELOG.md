# Changelog

All notable changes to Bamodo RosterWin, the Windows software inventory plugin for Zabbix agent 2.
The format follows Keep a Changelog; versions follow Semantic Versioning.

## [2.0.2] - 2026-12-01

First public release.

- Loadable plugin for Zabbix agent 2 7.0 or later on Windows 10 or Windows
  Server 2016 or later, 64-bit (amd64). The plugin reads the Uninstall
  registry keys of HKLM (64-bit and 32-bit) and, optionally, of HKCU, and
  opens them read-only.
- Item keys: `swinventory.software.discovery`, `swinventory.software.get`,
  `swinventory.software.info`, `swinventory.software.count`,
  `swinventory.software.hash` and `swinventory.software.hash.stable`. The keys
  accept the options `mode`, `include`, `exclude`, `hidesystem`, `hkcu` and
  `cachettl`.
- Configuration file `bamodo-swinventory.conf` with the parameters
  `Plugins.BamodoSWInventory.Default.*`. The plugin reuses a registry read
  for `Default.CacheTTL` seconds (default 300) and keeps the results per
  combination of options.
- Template "Windows software inventory by Zabbix agent 2", version 2.0.2,
  7.0 export format: 4 items, 3 triggers, 1 discovery rule, 2 item
  prototypes, 1 trigger prototype, 4 macros and 1 dashboard. The template was
  imported as a new template into Zabbix 7.0.32, 7.4.16 and 8.0.0.
- Release archive `bamodo-swinventory-plugin-2.0.2-windows-amd64.zip` with a
  `.sha256` file. It contains the binary, the configuration file, the
  PowerShell installer `Install-ZabbixSoftwareInventory.ps1`, the template
  and the documentation.
- Apache License 2.0.

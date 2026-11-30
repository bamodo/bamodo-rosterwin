# Bamodo RosterWin

Windows software inventory plugin for Zabbix agent 2.

Bamodo RosterWin is a loadable plugin for Zabbix agent 2 on Windows. It reads the Uninstall registry keys and returns the installed programs as a JSON list, a low-level discovery list, a count and two change hashes.

The repository also contains a Zabbix template that discovers each program, keeps its version and reports inventory changes.

Product page: https://bamodo.eu/products/bamodo-rosterwin/

## Requirements

| Component | Requirement |
|---|---|
| Zabbix agent 2 | 7.0 or later on the Windows host. The plugin is built with the Zabbix plugin SDK from the 7.0 release branch. |
| Windows | 64-bit (amd64) only. Windows 10 or Windows Server 2016 or later, the minimum that Go 1.26 binaries support. |
| Zabbix server and frontend | 7.0, 7.4 or 8.0 to import the template (export format 7.0). The template import was tested on 7.0.32, 7.4.16 and 8.0.0. |
| PowerShell installer (optional) | PowerShell 5.1 or later, run as Administrator. |

## Installation

### Release archive

Each release on [GitHub Releases](https://github.com/bamodo/bamodo-rosterwin/releases) provides `bamodo-swinventory-plugin-<version>-windows-amd64.zip` and a `.sha256` checksum file.

| Path in the archive | Content |
|---|---|
| `installer/zabbix-agent2-plugin-bamodo-swinventory.exe` | Plugin binary |
| `installer/bamodo-swinventory.conf` | Plugin configuration file |
| `installer/Install-ZabbixSoftwareInventory.ps1` | PowerShell installer |
| `template/template_swinventory_agent2.yaml` | Zabbix template and its `README.md` |
| `docs/` | `README.md`, `INSTALLATION-INSTRUCTIONS.md`, `TROUBLESHOOTING.md` |
| `LICENSE`, `NOTICE`, `THIRD-PARTY-NOTICES`, `README.txt` | License files and a short installation note |

1. Download the archive and its `.sha256` file to the Windows host.
2. Compare the SHA-256 of the archive with the value in the `.sha256` file:

   ```powershell
   (Get-FileHash .\bamodo-swinventory-plugin-2.0.2-windows-amd64.zip -Algorithm SHA256).Hash
   Get-Content .\bamodo-swinventory-plugin-2.0.2-windows-amd64.zip.sha256
   ```

   `Get-FileHash` prints uppercase hexadecimal; the `.sha256` file contains lowercase. The comparison is case-insensitive.
3. Extract the archive.
4. Install the files with the [PowerShell installer](#powershell-installer), or by hand:
   1. Copy `installer\zabbix-agent2-plugin-bamodo-swinventory.exe` to `C:\Program Files\Zabbix Agent 2\`.
   2. Copy `installer\bamodo-swinventory.conf` to `C:\Program Files\Zabbix Agent 2\zabbix_agent2.d\plugins.d\`.
   3. Check that `Plugins.BamodoSWInventory.System.Path` in the copied file points to the binary, and that an `Include` directive in `zabbix_agent2.conf` covers the `plugins.d` folder.
   4. Restart the agent:

      ```powershell
      Restart-Service "Zabbix Agent 2"
      ```

5. In the Zabbix frontend, import `template\template_swinventory_agent2.yaml` (Data collection > Templates > Import) and link "Windows software inventory by Zabbix agent 2" to the host.

### PowerShell installer

`Install-ZabbixSoftwareInventory.ps1` is in the `installer\` folder of the release archive, next to the binary and the configuration file. Run it from an elevated PowerShell session in that folder:

```powershell
.\Install-ZabbixSoftwareInventory.ps1
.\Install-ZabbixSoftwareInventory.ps1 -ZabbixPath "D:\Zabbix Agent 2"
.\Install-ZabbixSoftwareInventory.ps1 -Uninstall
```

The script refuses to start without Administrator privileges. Then it performs these steps:

1. checks that `zabbix_agent2.exe` exists in `-ZabbixPath` (default `C:\Program Files\Zabbix Agent 2`);
2. stops the `Zabbix Agent 2` service if it is running;
3. copies the binary to `-ZabbixPath` and the configuration file to `<ZabbixPath>\zabbix_agent2.d\plugins.d\`, keeping a previous configuration file as `bamodo-swinventory.conf.bak`;
4. renames a `bamodo-swinventory.conf` found directly in `zabbix_agent2.d\` to `bamodo-swinventory.conf.bak`, so that the plugin parameters are defined only once;
5. sets `Plugins.BamodoSWInventory.System.Path` to the installed binary;
6. warns when `zabbix_agent2.conf` has no `Include` directive for `plugins.d`;
7. starts the service again only if it was running in step 2.

`-Uninstall` stops a running service, removes the binary and the configuration file from `plugins.d` and from `zabbix_agent2.d`, and starts the service again if it was running.

### Verification

Run on the Zabbix server or proxy that polls the host:

```bash
zabbix_get -s <host address> -k swinventory.software.count
```

The command returns the number of programs after the configured filters. The `Server` parameter of the agent must allow the source address.

On the Windows host, `zabbix-agent2-plugin-bamodo-swinventory.exe -V` prints the plugin name, the version and, when set at build time, the build date. Started without arguments, the binary prints a message that Zabbix agent 2 must load it, then exits with code 1.

## Item keys

| Key | Parameters | Returned value | Units |
|---|---|---|---|
| `swinventory.software.discovery[<options>]` | [Options](#item-key-options) | LLD JSON `{"data":[...]}`. Each row contains `{#UNIQUEID}`, `{#NAME}`, `{#VERSION}` and `{#GUID}`. With `mode=full`, rows also contain `{#PUBLISHER}`, `{#INSTALLDATE}`, `{#INSTALLLOCATION}`, `{#UNINSTALLSTR}` and `{#SOURCE}` when the value is not empty. Rows are sorted by name, version and GUID. | None |
| `swinventory.software.get[<options>]` | [Options](#item-key-options); `mode` has no effect | JSON `{"data":[...]}` sorted by name. Each object contains `UNIQUEID`, `NAME`, `VERSION`, `GUID`, `PUBLISHER`, `INSTALLDATE`, `INSTALLLOCATION`, `UNINSTALLSTRING`, `SOURCE` and `SYSTEMCOMPONENT` (Boolean). | None |
| `swinventory.software.info[<uniqueid>,<options>]` | `<uniqueid>` is required, [options](#item-key-options) follow | JSON object with `uniqueid`, `name`, `version`, `guid`, `publisher`, `installdate`, `installlocation`, `uninstallstring` and `source`. A value that starts with `{` is looked up as a GUID; any other value is looked up as a display name. The item becomes unsupported when no entry matches or the filters exclude the entry. | None |
| `swinventory.software.count[<options>]` | [Options](#item-key-options); `mode` has no effect | Number of entries after the filters | None |
| `swinventory.software.hash[<options>]` | [Options](#item-key-options) | SHA-256 of the discovery JSON for the same options, 64 hexadecimal characters. The value changes with `mode` and with any field in the discovery rows. | None |
| `swinventory.software.hash.stable[<options>]` | [Options](#item-key-options); `mode` has no effect | SHA-256 over `UNIQUEID`, name, version and GUID of each discovery row, 64 hexadecimal characters. | None |

`UNIQUEID` is the GUID when the Uninstall subkey name has the form `{...}`; otherwise it is the display name. `SOURCE` is `HKLM64`, `HKLM32` or `HKCU`.

A key without parameters uses the plugin configuration file.

### Item key options

Options use the form `name=value`. Names are case-insensitive; a parameter without `=` is ignored.

| Option | Values | Replaces | Effect |
|---|---|---|---|
| `mode` | `rapid`, `full` | `Default.Mode` | Selects the fields of discovery rows. Other values are ignored. |
| `include` | Go regular expression (RE2) | `Default.IncludeRegex` | Keeps only entries whose display name matches. |
| `exclude` | Go regular expression (RE2) | `Default.ExcludeRegex` | Removes entries whose display name matches. |
| `hidesystem`, `hidesystemcomponents` | `true` or `1`; any other value means false | `Default.HideSystemComponents` | Removes entries with the registry value `SystemComponent` = 1. |
| `hkcu`, `searchhkcu` | `true` or `1`; any other value means false | `Default.IncludeHKCU` | Also reads the HKCU Uninstall key. |
| `cachettl` | Go duration, for example `300s` or `30m` | `Default.CacheTTL` | Maximum age of the registry read used for the request. `0` reads the registry for every request. A number without a unit, other than `0`, is ignored. |

An empty or invalid regular expression is ignored, and the configured value applies. An item regular expression replaces the configured one; the two are not combined. Quote a parameter that contains a comma or `]`, as in any Zabbix item key.

```text
swinventory.software.discovery[mode=full,exclude=^(Security Update|Update for),cachettl=30m]
```

## Configuration

Zabbix agent 2 reads `bamodo-swinventory.conf`. The shipped file sets the values in the "Shipped file" column.

| Parameter | Default when omitted | Shipped file | Allowed values | Effect |
|---|---|---|---|---|
| `Plugins.BamodoSWInventory.System.Path` | None, mandatory | `C:\Program Files\Zabbix Agent 2\zabbix-agent2-plugin-bamodo-swinventory.exe` | Path | Zabbix agent 2 starts the plugin from this path. |
| `Plugins.BamodoSWInventory.Default.Mode` | `rapid` | `rapid` | `rapid`, `full` | Fields of discovery rows. |
| `Plugins.BamodoSWInventory.Default.CacheTTL` | `300` | `300` | 1-3600 (seconds) | Maximum age of a registry read. |
| `Plugins.BamodoSWInventory.Default.HideSystemComponents` | `true` | `true` | `true`, `false` | Removes entries with `SystemComponent` = 1. |
| `Plugins.BamodoSWInventory.Default.IncludeHKCU` | `false` | `false` | `true`, `false` | Also reads the HKCU Uninstall key. |
| `Plugins.BamodoSWInventory.Default.ExcludeRegex` | Empty | `^(Security Update\|Cumulative Update\|Update for\|Microsoft Visual C\+\+.*Redistributable)` | Go regular expression | Removes entries whose display name matches. |
| `Plugins.BamodoSWInventory.Default.IncludeRegex` | Empty | Not set | Go regular expression | Keeps only entries whose display name matches. |

Parameter names must use the exact case `Plugins.BamodoSWInventory.*`. The plugin rejects the configuration when `Mode` is not `rapid` or `full`, when a regular expression does not compile, or when `CacheTTL` is out of range.

The plugin has no timeout parameter: Zabbix agent 2 applies the item timeout to each request.

A filter applies in this order: system components, then `include`, then `exclude`. An entry that matches both regular expressions is removed.

Priority, from highest to lowest:

1. item key options;
2. `Plugins.BamodoSWInventory.Default.*`;
3. the defaults in the "Default when omitted" column.

The plugin has no named sessions.

### Caching

- The plugin keeps one read of the Uninstall keys for HKLM only and one for HKLM plus HKCU. A request reads the registry again when the kept read is older than its `cachettl` (or `Default.CacheTTL`).
- Each key keeps its result per combination of options (`mode`, `include`, `exclude`, `hidesystem`, `hkcu`). Two items with different options never receive each other's value.
- A result is reused only while the registry read it was built from is current. At most 64 results are kept.
- `discovery`, `hash` and `hash.stable` share one result per combination of options.

The plugin opens registry keys read-only, does not open network connections and keeps no state files.

## Template

`templates/swinventory_agent2/template_swinventory_agent2.yaml` defines the template "Windows software inventory by Zabbix agent 2", version 2.0.2, vendor bamodo, in the groups `Templates/Operating systems` and `Templates/Bamodo`. [templates/swinventory_agent2/README.md](templates/swinventory_agent2/README.md) lists every object with its key and expression.

The template uses the 7.0 export format. It was imported as a new template into Zabbix 7.0.32, 7.4.16 and 8.0.0, with the same object counts in each version:

| Object | Count |
|---|---|
| Items | 4 (3 Zabbix agent, 1 dependent) |
| Triggers | 3 |
| Discovery rules | 1 |
| Item prototypes | 2 |
| Trigger prototypes | 1 |
| Macros | 4 |
| Dashboards | 1 |
| Value maps | 0 |

Zabbix polls three plugin keys every 4h. Each passes the `{$SOFTWARE.*}` macros as options:

| Item | Key | Options from macros | History |
|---|---|---|---|
| Software inventory: Get list | `swinventory.software.get[...]` | `cachettl`, `exclude`, `hidesystem`, `hkcu` | 1h |
| Software inventory: Count | `swinventory.software.count[...]` | `cachettl`, `exclude`, `hidesystem`, `hkcu` | 180d |
| Software inventory: Hash (stable) | `swinventory.software.hash.stable[...]` | `cachettl`, `exclude`, `hidesystem`, `hkcu` | 180d |

The other objects use the master item `swinventory.software.get[...]`:

- "Software inventory: Installed today" is a dependent item. Its JavaScript step lists the programs whose `INSTALLDATE` equals the current date, or returns `No software installed today`.
- The discovery rule "Software discovery" (key `swinventory.software.discovery`) is a dependent rule. It does not call the plugin discovery key. LLD macro paths return `{#UNIQUEID}`, `{#NAME}`, `{#VERSION}`, `{#GUID}`, `{#PUBLISHER}`, `{#INSTALLDATE}`, `{#INSTALLLOCATION}` and `{#SOURCE}`. Lost resources are deleted after 4d.
- The item prototype "Software [{#NAME}]: Info" (`swinventory.software.info[{#UNIQUEID}]`) is a dependent item. A JSONPath step selects the program from the master value; the item does not call the plugin `info` key.
- The item prototype "Software [{#NAME}]: Version" (`swinventory.software.version[{#UNIQUEID}]`) is a calculated item with the formula `"{#VERSION}"`. A regular expression step keeps `\d+\.\d+(?:\.\d+)?` and discards values without a match.

The template sets no `include` option, so `Default.IncludeRegex` in the configuration file applies to every item. An empty `{$SOFTWARE.EXCLUDE.REGEX}` keeps `Default.ExcludeRegex`. The template sets no `mode` option, because `mode` does not change the values of `get`, `count` and `hash.stable`.

| Trigger | Severity | Problem condition | Recovery |
|---|---|---|---|
| Software inventory: Inventory changed | Information | The last two values of `swinventory.software.hash.stable[...]` differ. | None; manual close |
| Software inventory: No data for 12h | Warning | The master item `get` has received no value for 12h. | When data arrives |
| Software inventory: New software installed (total {ITEM.VALUE1}) | Information | `swinventory.software.count[...]` changed and "Installed today" lists at least one program. `{ITEM.VALUE1}` is the total count. | The count does not change between two polls |
| Software [{#NAME}]: Version changed to {ITEM.VALUE} (prototype) | Information | The version item changed. | None; manual close |

| Macro | Default | Passed as |
|---|---|---|
| `{$SOFTWARE.CACHE.TTL}` | `300` | `cachettl`, with the suffix `s` added by the key |
| `{$SOFTWARE.EXCLUDE.REGEX}` | `^(Security Update\|Cumulative Update\|Update for\|Microsoft Visual C\+\+.*Redistributable)` | `exclude` |
| `{$SOFTWARE.HIDE.SYSTEM}` | `true` | `hidesystem` |
| `{$SOFTWARE.INCLUDE.HKCU}` | `false` | `hkcu` |

The dashboard "Software list" contains one Honeycomb widget, "Installed software versions". It shows the last value of every item with the tag `report: softwarepackage`, which the version item prototype sets, labelled with the item name. The Honeycomb widget exists with the same fields in Zabbix 7.0, 7.4 and 8.0.

## Installation dates

The plugin uses the first source that returns a value:

| Order | Source | Condition |
|---|---|---|
| 1 | Registry value `InstallDate`, converted from `YYYYMMDD` to `YYYY-MM-DD` | The value has exactly 8 digits. |
| 2 | Creation date of the `InstallLocation` folder | `InstallLocation` is set and the folder can be read. |
| 3 | Creation date of the folder that contains the executable in `UninstallString` | Source 2 returned no date. Strings that start with `msiexec`, relative paths and drive roots are skipped. |
| 4 | None | The date is empty. Discovery rows omit `{#INSTALLDATE}`; `get` and `info` return an empty string. |

A folder creation date shows when the folder was created, which can differ from the installation date. The date uses the local time zone of the Windows host.

## Limitations

- The plugin reads only these keys: `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, `HKLM\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall` and, when enabled, `HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`. Software without an entry there, such as portable programs, is not reported.
- Subkeys without a `DisplayName` value are skipped.
- HKCU is the hive of the account that runs Zabbix agent 2. Per-user installations of other users are not reported.
- Entries with the same GUID and the same display name (case-insensitive) are reported once. The first entry wins, in the order HKLM 64-bit, HKLM 32-bit, HKCU. Two programs without a GUID and with the same display name are therefore reported once.
- "Installed today" compares `INSTALLDATE` with the current date of the Zabbix server or proxy that runs the preprocessing.
- The JSONPath step of "Software [{#NAME}]: Info" quotes `{#UNIQUEID}` with single quotes. For a program without a GUID whose display name contains `'`, the item becomes unsupported.

## Troubleshooting

| Symptom | Check |
|---|---|
| Items are unsupported with an unknown key error | `Plugins.BamodoSWInventory.System.Path` points to the binary; an `Include` directive covers `bamodo-swinventory.conf`; parameter names use the exact case `BamodoSWInventory`. Restart the agent after changes. |
| Settings in `plugins.d\bamodo-swinventory.conf` seem to have no effect | A second `bamodo-swinventory.conf` directly in `zabbix_agent2.d\` defines the plugin parameters twice when an `Include` directive covers that folder too. Keep only the file in `plugins.d`. |
| `zabbix_agent2.exe -t swinventory.software.count` fails with "All pipe instances are busy" | The agent service is running. Use `zabbix_get` from the server or proxy, or stop the service before `-t`. |
| A program is missing | `ExcludeRegex`, `IncludeRegex`, `HideSystemComponents` and the `{$SOFTWARE.*}` host macros. Check that the program has an entry in the Uninstall keys listed under [Limitations](#limitations). |
| An installation or removal appears late | The template polls every 4h, and the plugin reuses a registry read for the cache lifetime. Use "Execute now" on the master item `get` after the cache lifetime has passed. |
| `swinventory.software.info` returns "not found or excluded by filters" | The value must be the GUID with braces, or the exact display name. The filters of the item also apply. |

[TROUBLESHOOTING.md](TROUBLESHOOTING.md) contains detailed checks. [INSTALLATION-INSTRUCTIONS.md](INSTALLATION-INSTRUCTIONS.md) describes the manual installation step by step.

## Building from source

The build requires Go 1.26.10 or later (`go.mod`). With an older Go installed, set `GOTOOLCHAIN=auto` to download the required toolchain. `main_windows.go` has the `windows` build constraint, so builds on Linux must set `GOOS=windows`:

```bash
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X 'main.buildDate=$(date -u '+%Y-%m-%d %H:%M:%S UTC')'" \
  -o zabbix-agent2-plugin-bamodo-swinventory.exe .
```

The unit tests cover the configuration defaults, the item key options, the cache and the JSON output. They do not use the registry and run on any platform:

```bash
go test ./...
```

`./build-windows.sh` builds the binary and the release layout in `build/bamodo-swinventory-plugin-<version>-windows-amd64/`. It also creates the `.zip`, the `.sha256` file and `build/BUILD-MANIFEST.txt`. The script stops when the version in `main_windows.go`, the template and the installer differ. It requires `go`, `zip` and `sha256sum`.

Optional `-X` values in `-ldflags`:

| Flag | Effect on the `-V` output |
|---|---|
| `-X 'main.buildDate=<date>'` | Prints `Build Date: <date>`. Without it, the line is omitted. |
| `-X 'main.licensedTo=<name>'` | Prints `Licensed to: <name>`. Without it, the line is omitted. |

## License

Apache License 2.0, copyright 2026 bamodo. See [LICENSE](LICENSE), [NOTICE](NOTICE) and [THIRD-PARTY-NOTICES](THIRD-PARTY-NOTICES) for the licenses of the linked components.

Report bugs and feature requests in [GitHub issues](https://github.com/bamodo/bamodo-rosterwin/issues). Include the output of `zabbix-agent2-plugin-bamodo-swinventory.exe -V` and the Zabbix agent 2 version.

## Trademarks

Zabbix is a registered trademark of Zabbix LLC. Windows is a trademark of the Microsoft group of companies. Bamodo is not affiliated with or endorsed by Zabbix LLC or Microsoft.

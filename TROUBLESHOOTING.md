# Troubleshooting

Checks for common problems of Bamodo RosterWin, the Windows software inventory plugin for Zabbix agent 2. The paths assume the default agent folder `C:\Program Files\Zabbix Agent 2`.

## Quick checks

On the Zabbix server or proxy that polls the host:

```bash
zabbix_get -s <host address> -k swinventory.software.count
zabbix_get -s <host address> -k swinventory.software.hash.stable
```

On the Windows host, in PowerShell:

```powershell
Get-Service "Zabbix Agent 2"
& "C:\Program Files\Zabbix Agent 2\zabbix-agent2-plugin-bamodo-swinventory.exe" -V
Select-String -Path "C:\Program Files\Zabbix Agent 2\zabbix_agent2.log" -Pattern "BamodoSWInventory|swinventory" | Select-Object -Last 20
```

Expected: a number, a 64-character hexadecimal hash, the service in state `Running` and the plugin version banner.

## Items are unsupported

| Error or symptom | Cause and check |
|---|---|
| Unsupported item key | Zabbix agent 2 has not loaded the plugin. Check the [plugin loading](#plugin-loading) items below. |
| `software with UNIQUEID "..." not found or excluded by filters` | `swinventory.software.info` received a value that matches no entry. Use the GUID with braces or the exact display name; the filters of the item also apply. |
| `timeout occurred while gathering data` | The registry read took longer than the item timeout. Increase the timeout of the item or of the agent (`Timeout` in `zabbix_agent2.conf`). The plugin has no timeout parameter of its own. |
| `nodata` problem "Software inventory: No data for 12h" | The master item "Software inventory: Get list" received no value for 12h. The agent is stopped, the host is unreachable or the item is unsupported. |

### Plugin loading

1. The binary exists: `Test-Path "C:\Program Files\Zabbix Agent 2\zabbix-agent2-plugin-bamodo-swinventory.exe"`.
2. The configuration file exists in `zabbix_agent2.d\plugins.d\`, and `Plugins.BamodoSWInventory.System.Path` in it points to the binary.
3. `zabbix_agent2.conf` includes the folder:

   ```powershell
   Select-String -Path "C:\Program Files\Zabbix Agent 2\zabbix_agent2.conf" -Pattern '^\s*Include\s*=.*plugins\.d'
   ```

4. The parameter names use the exact case `Plugins.BamodoSWInventory.*`. A name that differs only in letter case is not reported as an error by Zabbix agent 2: the plugin is never loaded and `zabbix_agent2.exe -t swinventory.software.count` hangs until the timeout. Compare the names with the banner of `-V`.
5. Only one configuration file defines the plugin. Delete a `bamodo-swinventory.conf` found directly in `zabbix_agent2.d\` when `plugins.d\bamodo-swinventory.conf` exists.
6. The account that runs the service, `NT AUTHORITY\SYSTEM` by default, can read and execute the binary and read the configuration file:

   ```powershell
   (Get-Acl "C:\Program Files\Zabbix Agent 2\zabbix-agent2-plugin-bamodo-swinventory.exe").Access |
       Format-Table IdentityReference, FileSystemRights
   ```

7. Security software does not block the binary. Check its logs for `zabbix-agent2-plugin-bamodo-swinventory.exe`.

Restart the service after every change.

## The agent does not start

1. Read the last lines of the agent log:

   ```powershell
   Get-Content "C:\Program Files\Zabbix Agent 2\zabbix_agent2.log" -Tail 50
   ```

2. Check the values in `bamodo-swinventory.conf`. The plugin rejects the configuration when:
   - `Default.Mode` is not `rapid` or `full` (lowercase);
   - `Default.CacheTTL` is outside 1-3600 or not a number of seconds (`300`, not `5m`);
   - `Default.ExcludeRegex` or `Default.IncludeRegex` is not a valid Go regular expression.
3. To confirm that the plugin configuration is the cause, rename `bamodo-swinventory.conf` to `bamodo-swinventory.conf.bak` and start the service. If it starts, correct the file and rename it back.

## Programs are missing

| Check | Detail |
|---|---|
| Exclude filter | `{$SOFTWARE.EXCLUDE.REGEX}` on the host or template, then `Default.ExcludeRegex` when the macro is empty. `^Microsoft` excludes every program whose name starts with Microsoft. |
| Include filter | `Default.IncludeRegex` applies to every template item, because the template sets no `include` option. |
| System components | `{$SOFTWARE.HIDE.SYSTEM}` = `true` hides entries with `SystemComponent` = 1, as Apps & Features does. Set it to `false` to report them. |
| Per-user installations | Programs installed for one user are in HKCU. `{$SOFTWARE.INCLUDE.HKCU}` = `true` reads only the hive of the account that runs Zabbix agent 2. |
| Registry entry | The program must have a `DisplayName` in one of the Uninstall keys. |

List the entries that the plugin can see:

```powershell
Get-ItemProperty "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*",
                 "HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*" |
    Where-Object { $_.DisplayName } |
    Select-Object DisplayName, DisplayVersion, Publisher, InstallDate, SystemComponent |
    Sort-Object DisplayName
```

Compare the count with the plugin, using the same options as the template:

```bash
zabbix_get -s <host address> -k 'swinventory.software.count[hidesystem=false,exclude=^$]'
```

`exclude=^$` matches only an empty name, so it disables the configured exclude filter for this request.

## Changes appear late

- The template polls "Software inventory: Get list", "Count" and "Hash (stable)" every 4h.
- The plugin reuses a registry read for the cache lifetime: `{$SOFTWARE.CACHE.TTL}` seconds for the template items, `Default.CacheTTL` for keys without options.
- The discovery rule "Software discovery" depends on "Software inventory: Get list" and runs when that item receives a value.

To see a change at once, wait for the cache lifetime, then use Execute now on the three items. For a test, `cachettl=0` makes the plugin read the registry for that request:

```bash
zabbix_get -s <host address> -k 'swinventory.software.hash.stable[cachettl=0]'
```

## The hash changes without an installation

- `swinventory.software.hash` covers every field of the discovery rows, so it changes with `mode` and with fields such as the publisher. Use `swinventory.software.hash.stable`, which covers only UNIQUEID, name, version and GUID.
- Different options give different hashes. "Software inventory: Hash (stable)" passes the `{$SOFTWARE.*}` macros as options, so a change of these macros can change the next value once.

## `-t` fails with "All pipe instances are busy"

`zabbix_agent2.exe -t <key>` works only while the service is stopped. Use `zabbix_get` from the server or proxy, or stop the service first:

```powershell
Stop-Service "Zabbix Agent 2"
& "C:\Program Files\Zabbix Agent 2\zabbix_agent2.exe" -t swinventory.software.count
Start-Service "Zabbix Agent 2"
```

## Debug logging

1. Set `DebugLevel=4` in `zabbix_agent2.conf` and restart the service.
2. Follow the log:

   ```powershell
   Get-Content "C:\Program Files\Zabbix Agent 2\zabbix_agent2.log" -Wait -Tail 50
   ```

3. At debug level the plugin logs the configuration it loaded (`Mode`, `CacheTTL`, `HideSystemComponents`, `IncludeHKCU`).
4. Set `DebugLevel=3` again and restart the service.

## Template problems

| Symptom | Check |
|---|---|
| No discovered programs | "Software inventory: Get list" is supported and has a value; the discovery rule "Software discovery" is enabled. |
| "Software [{#NAME}]: Info" is unsupported | The program is no longer in the list, or its display name contains `'` and it has no GUID: the JSONPath step quotes `{#UNIQUEID}` with single quotes. |
| The dashboard "Software list" is empty | The Honeycomb widget shows items with the tag `report: softwarepackage`, created by discovery, that already have a value. |
| "New software installed" never fires | The trigger needs a changed count and a program whose install date is today on the Zabbix server or proxy. A program without an install date is never "installed today". |

## Support requests

Report problems in the [GitHub issues](https://github.com/bamodo/bamodo-rosterwin/issues) or to support@bamodo.eu, with:

- the output of `zabbix-agent2-plugin-bamodo-swinventory.exe -V`;
- the Zabbix agent 2 version and the Windows version and build;
- `bamodo-swinventory.conf` and the `{$SOFTWARE.*}` macros of the host;
- the error shown for the item in the Zabbix frontend and the relevant lines of `zabbix_agent2.log`.

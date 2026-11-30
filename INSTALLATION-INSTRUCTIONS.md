# Installation instructions

Manual installation of Bamodo RosterWin, the Windows software inventory plugin for Zabbix agent 2. [README.md](README.md) describes the PowerShell installer, the item keys and the configuration parameters.

## Prerequisites

- Zabbix agent 2 7.0 or later, installed as the `Zabbix Agent 2` service.
- Windows 10 or Windows Server 2016 or later, 64-bit (amd64). Go 1.26, used to build the plugin, does not support older Windows versions.
- Administrator privileges on the Windows host.
- Zabbix server and frontend 7.0, 7.4 or 8.0 for the template.

## Step 1: get the files

Download `bamodo-swinventory-plugin-<version>-windows-amd64.zip` and its `.sha256` file from [GitHub Releases](https://github.com/bamodo/bamodo-rosterwin/releases), check the checksum as described in the README and extract the archive, for example to `C:\Temp\bamodo-swinventory\`.

| File in the archive | Purpose |
|---|---|
| `installer\zabbix-agent2-plugin-bamodo-swinventory.exe` | Plugin binary |
| `installer\bamodo-swinventory.conf` | Plugin configuration file |
| `installer\Install-ZabbixSoftwareInventory.ps1` | PowerShell installer; it performs steps 2 to 4 |
| `template\template_swinventory_agent2.yaml` | Zabbix template |

To use the PowerShell installer instead of steps 2 to 4, run `.\Install-ZabbixSoftwareInventory.ps1` from an elevated PowerShell session in the `installer\` folder, then continue with step 5.

## Step 2: copy the files

Run in an elevated PowerShell session:

```powershell
$src = "C:\Temp\bamodo-swinventory\bamodo-swinventory-plugin-2.0.2-windows-amd64\installer"
$dst = "C:\Program Files\Zabbix Agent 2"
New-Item -ItemType Directory -Force "$dst\zabbix_agent2.d\plugins.d" | Out-Null
Copy-Item "$src\zabbix-agent2-plugin-bamodo-swinventory.exe" $dst
Copy-Item "$src\bamodo-swinventory.conf" "$dst\zabbix_agent2.d\plugins.d\"
```

| File | Destination |
|---|---|
| `zabbix-agent2-plugin-bamodo-swinventory.exe` | `C:\Program Files\Zabbix Agent 2\` |
| `bamodo-swinventory.conf` | `C:\Program Files\Zabbix Agent 2\zabbix_agent2.d\plugins.d\` |

For an agent installed in another folder, copy the files to the same relative locations and set `Plugins.BamodoSWInventory.System.Path` in `bamodo-swinventory.conf` to the full path of the binary.

## Step 3: check the agent configuration

`zabbix_agent2.conf` must include the `plugins.d` folder:

```powershell
Select-String -Path "C:\Program Files\Zabbix Agent 2\zabbix_agent2.conf" -Pattern '^\s*Include\s*=.*plugins\.d'
```

If the command prints nothing, add this line to `zabbix_agent2.conf`:

```ini
Include=.\zabbix_agent2.d\plugins.d\*.conf
```

## Step 4: restart the agent

```powershell
Restart-Service "Zabbix Agent 2"
Get-Service "Zabbix Agent 2"
```

The service status must be `Running`. If the service stops, read the end of `zabbix_agent2.log` in the agent folder: an invalid `Mode`, `CacheTTL` or regular expression in `bamodo-swinventory.conf` makes the agent reject the plugin configuration.

## Step 5: verify the plugin

On the Zabbix server or proxy that polls the host:

```bash
zabbix_get -s <host address> -k swinventory.software.count
zabbix_get -s <host address> -k swinventory.software.hash.stable
```

The first command returns the number of programs, the second a 64-character hexadecimal hash. The `Server` parameter of the agent must allow the address of the Zabbix server or proxy.

`zabbix_agent2.exe -t <key>` on the Windows host works only while the service is stopped; with the service running it fails with "All pipe instances are busy".

## Step 6: import and link the template

1. In the Zabbix frontend, go to Data collection > Templates and click Import.
2. Select `template\template_swinventory_agent2.yaml`. When the template already exists, keep "Update existing" checked: every object keeps its UUID and its history.
3. Click Import.
4. Go to Data collection > Hosts, open the Windows host and link "Windows software inventory by Zabbix agent 2" in the Templates field.
5. Override the `{$SOFTWARE.*}` macros on the host when the defaults do not fit. The template README lists them.

The template polls its items every 4h. To collect data at once, open Data collection > Hosts > Items for the host, select "Software inventory: Get list", "Software inventory: Count" and "Software inventory: Hash (stable)", and click Execute now. The discovery rule "Software discovery" is a dependent rule: it runs when "Software inventory: Get list" receives a value.

## Configuration changes

Edit `C:\Program Files\Zabbix Agent 2\zabbix_agent2.d\plugins.d\bamodo-swinventory.conf` and restart the service. The template macros override the `Default.*` parameters for the items of the template; see the README for the priority rules.

## Uninstallation

1. In the Zabbix frontend, unlink the template from the hosts. "Unlink and clear" also deletes the items and their history.
2. Remove the plugin files, with the installer (`.\Install-ZabbixSoftwareInventory.ps1 -Uninstall`) or by hand:

   ```powershell
   Stop-Service "Zabbix Agent 2"
   Remove-Item "C:\Program Files\Zabbix Agent 2\zabbix-agent2-plugin-bamodo-swinventory.exe"
   Remove-Item "C:\Program Files\Zabbix Agent 2\zabbix_agent2.d\plugins.d\bamodo-swinventory.conf"
   Start-Service "Zabbix Agent 2"
   ```

## Support

Report problems in the [GitHub issues](https://github.com/bamodo/bamodo-rosterwin/issues) or to support@bamodo.eu. Include the output of `zabbix-agent2-plugin-bamodo-swinventory.exe -V`, the Zabbix agent 2 version and the relevant lines of `zabbix_agent2.log`. [TROUBLESHOOTING.md](TROUBLESHOOTING.md) lists checks for common problems.

## Trademarks

Zabbix is a registered trademark of Zabbix LLC. Windows is a trademark of the Microsoft group of companies.

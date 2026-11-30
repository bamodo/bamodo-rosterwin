# Windows software inventory by Zabbix agent 2

## Overview

The template collects the software inventory of a Windows host through Bamodo RosterWin, the Windows software inventory plugin for Zabbix agent 2 (package `bamodo-swinventory-plugin`). The plugin reads the Uninstall registry keys (HKLM and, optionally, HKCU) and returns the installed programs as JSON.

The template discovers every program with a stable `{#UNIQUEID}` (the product GUID, or the display name when no GUID exists). It keeps one version item per program, counts the programs and reports installations, removals and version changes.

Template version: 2.0.2 (vendor bamodo).

## Requirements

- Zabbix server and frontend 7.0, 7.4 or 8.0. The file uses the 7.0 export format.
- Zabbix agent 2 on the Windows host with Bamodo RosterWin 2.0.2 or later: binary `zabbix-agent2-plugin-bamodo-swinventory.exe` next to `zabbix_agent2.exe`, configuration file `bamodo-swinventory.conf` in `zabbix_agent2.d\plugins.d\`.

## Tested versions

The template was imported as a new template with `configuration.import` into Zabbix 7.0.32, 7.4.16 and 8.0.0 (official `zabbix-server-pgsql` and `zabbix-web-nginx-pgsql` images, 2026-11-30). Each version reports 4 items, 3 triggers, 1 discovery rule, 2 item prototypes, 1 trigger prototype, 4 macros and 1 dashboard.

The Honeycomb widget of the dashboard renders text items in all three versions.

The plugin build is tested by unit tests and cross-compilation; a run against a Windows host is not part of this test.

## Configuration

Linking the template is enough on a host where the plugin is installed. The polled items pass the `{$SOFTWARE.*}` macros below as item key parameters; override the macros on the host when the defaults do not fit.

| Item | Parameters from macros |
|---|---|
| Software inventory: Get list | `cachettl`, `exclude`, `hidesystem`, `hkcu` |
| Software inventory: Count | `cachettl`, `exclude`, `hidesystem`, `hkcu` |
| Software inventory: Hash (stable) | `cachettl`, `exclude`, `hidesystem`, `hkcu` |

The same settings exist as `Plugins.BamodoSWInventory.Default.*` in the plugin configuration file. An item parameter replaces the configured value; an empty parameter, such as an empty `{$SOFTWARE.EXCLUDE.REGEX}`, keeps the configured value. The template sets no `include` parameter, so `Plugins.BamodoSWInventory.Default.IncludeRegex` applies to every item. It sets no `mode` parameter either, because `mode` does not change the values of these three keys.

## Setup

1. Install the plugin on the Windows host (see the repository README or `INSTALLATION-INSTRUCTIONS.md`) and restart the Zabbix agent 2 service.
2. Import `template_swinventory_agent2.yaml`. When the template already exists, check "Update existing": every object keeps its UUID, so the items keep their history.
3. Link the template to the host.

### Macros used

|Name|Description|Default|
|----|-----------|-------|
|`{$SOFTWARE.CACHE.TTL}`|Cache lifetime in seconds, passed as cachettl to get, count and hash.stable. Within this time the plugin reuses one read of the Uninstall registry keys. Default: 300.|`300`|
|`{$SOFTWARE.EXCLUDE.REGEX}`|Go regular expression (RE2), passed as exclude to get, count and hash.stable. Programs whose display name matches are not reported. When empty, the plugin applies Plugins.BamodoSWInventory.Default.ExcludeRegex from its configuration file.|`^(Security Update\|Cumulative Update\|Update for\|Microsoft Visual C\+\+.*Redistributable)`|
|`{$SOFTWARE.HIDE.SYSTEM}`|Passed as hidesystem to get, count and hash.stable. 'true' hides entries with the registry value SystemComponent=1, as Apps & Features does; 'false' reports them.|`true`|
|`{$SOFTWARE.INCLUDE.HKCU}`|Passed as hkcu to get, count and hash.stable. 'true' also reads the HKCU Uninstall key. HKCU is the hive of the account that runs Zabbix agent 2, so per-user installations of other users are not reported.|`false`|

### Items

|Name|Description|Type|Key and additional info|
|----|-----------|----|-----------------------|
|Software inventory: Hash (stable)||Zabbix agent|`swinventory.software.hash.stable[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}]`|
|Software inventory: Count||Zabbix agent|`swinventory.software.count[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}]`|
|Software inventory: Installed today|Programs whose install date is the current date of the Zabbix server or proxy, one per line as name, version and publisher. Returns "No software installed today" when there are none.|Dependent item|`swinventory.software.installed.today`<br>Master item: `swinventory.software.get[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}]`<br>Preprocessing: JavaScript (script in the template)|
|Software inventory: Get list||Zabbix agent|`swinventory.software.get[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}]`<br>Preprocessing: Check for not supported value: `-1` (on fail: custom value `-1`)|

### Triggers

|Name|Description|Expression|Severity|Dependencies and additional info|
|----|-----------|----------|--------|--------------------------------|
|Software inventory: New software installed (total {ITEM.VALUE1})|The number of programs changed and at least one program has today's install date. Installed today: {ITEM.VALUE2} Total number of programs: {ITEM.VALUE1}|`change(/Windows software inventory by Zabbix agent 2/swinventory.software.count[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}])>0 and last(/Windows software inventory by Zabbix agent 2/swinventory.software.installed.today)<>"No software installed today"`|Info|Recovery expression: `change(/Windows software inventory by Zabbix agent 2/swinventory.software.count[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}])=0`|
|Software inventory: Inventory changed|The stable hash of the software list changed on {HOST.NAME}: a program was installed or removed, or its version changed. The value of "Software inventory: Get list" and the items of the "Software discovery" rule show the current list.|`last(/Windows software inventory by Zabbix agent 2/swinventory.software.hash.stable[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}],#1)<>last(/Windows software inventory by Zabbix agent 2/swinventory.software.hash.stable[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}],#2) and length(last(/Windows software inventory by Zabbix agent 2/swinventory.software.hash.stable[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}]))>0`|Info|Manual close: Yes|
|Software inventory: No data for 12h|The master item has not returned a value for 12h. Check that Zabbix agent 2 is running on the host, that the BamodoSWInventory plugin is loaded (Plugins.BamodoSWInventory.System.Path) and that the item is supported.|`nodata(/Windows software inventory by Zabbix agent 2/swinventory.software.get[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}],12h)=1`|Warning||

### LLD rule Software discovery

|Name|Description|Type|Key and additional info|
|----|-----------|----|-----------------------|
|Software discovery||Dependent item|`swinventory.software.discovery`<br>Keep lost resources period: `4d`|

### Item prototypes for Software discovery

|Name|Description|Type|Key and additional info|
|----|-----------|----|-----------------------|
|Software [{#NAME}]: Info||Dependent item|`swinventory.software.info[{#UNIQUEID}]`<br>Master item: `swinventory.software.get[cachettl={$SOFTWARE.CACHE.TTL}s,exclude={$SOFTWARE.EXCLUDE.REGEX},hidesystem={$SOFTWARE.HIDE.SYSTEM},hkcu={$SOFTWARE.INCLUDE.HKCU}]`<br>Preprocessing: Check for not supported value: `-1` (on fail: custom value `{"status":"removed"}`); JSON Path: `$.data[?(@.UNIQUEID == '{#UNIQUEID}')]`|
|Software [{#NAME}]: Version||Calculated|`swinventory.software.version[{#UNIQUEID}]`<br>Formula: `"{#VERSION}"`<br>Preprocessing: Check for not supported value: `-1` (on fail: custom value `{"status":"removed"}`); Regular expression: `\d+\.\d+(?:\.\d+)?`, `\0` (on fail: discard value )|

### Trigger prototypes for Software discovery

|Name|Description|Expression|Severity|Dependencies and additional info|
|----|-----------|----------|--------|--------------------------------|
|Software [{#NAME}]: Version changed to {ITEM.VALUE}|The version of {#NAME} changed to {ITEM.VALUE}. The history of the item holds the previous version.|`change(/Windows software inventory by Zabbix agent 2/swinventory.software.version[{#UNIQUEID}])<>0`|Info|Manual close: Yes|

### Dashboard

The dashboard "Software list" contains one Honeycomb widget, "Installed software versions". It shows the last value of every item with the tag `report: softwarepackage`, which the version item prototype sets, labelled with the item name.

## Feedback

Report problems and requests in the GitHub issues of the repository (https://github.com/bamodo/bamodo-rosterwin/issues) or to support@bamodo.eu.

## License

Apache License 2.0, see the `LICENSE` file of the repository. Vendor: bamodo (https://bamodo.eu).

## Trademarks

Zabbix is a registered trademark of Zabbix LLC. Windows is a trademark of the Microsoft group of companies. bamodo is not affiliated with Zabbix LLC or Microsoft.

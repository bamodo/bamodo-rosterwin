<#
.SYNOPSIS
    Installs Bamodo RosterWin, the Windows software inventory plugin for Zabbix agent 2.

.DESCRIPTION
    Copies the plugin binary next to zabbix_agent2.exe and the configuration file to
    zabbix_agent2.d\plugins.d\, then sets Plugins.BamodoSWInventory.System.Path to the
    installed binary. The Zabbix Agent 2 service is stopped during the copy and started
    again only if it was running before.

    Run the script from the installer\ folder of the extracted release archive, where it
    sits next to the binary and the configuration file.

.PARAMETER ZabbixPath
    Zabbix agent 2 installation directory. Default: C:\Program Files\Zabbix Agent 2

.PARAMETER Uninstall
    Removes the plugin binary and its configuration file.

.EXAMPLE
    .\Install-ZabbixSoftwareInventory.ps1

.EXAMPLE
    .\Install-ZabbixSoftwareInventory.ps1 -ZabbixPath "D:\Zabbix Agent 2"

.EXAMPLE
    .\Install-ZabbixSoftwareInventory.ps1 -Uninstall

.NOTES
    Version: 2.0.2
    Vendor: bamodo (https://bamodo.eu)
    License: Apache License 2.0
    Requires: PowerShell 5.1 or later, Administrator privileges
#>

[CmdletBinding()]
param(
    [Parameter()]
    [string]$ZabbixPath = "C:\Program Files\Zabbix Agent 2",

    [Parameter()]
    [switch]$Uninstall
)

#Requires -RunAsAdministrator

$ErrorActionPreference = "Stop"

$InstallerVersion = "2.0.2"
$PluginName = "zabbix-agent2-plugin-bamodo-swinventory.exe"
$ConfigName = "bamodo-swinventory.conf"
$ServiceName = "Zabbix Agent 2"

function Write-Success {
    param([string]$Message)
    Write-Host "[OK] $Message" -ForegroundColor Green
}

function Write-Info {
    param([string]$Message)
    Write-Host "[INFO] $Message" -ForegroundColor Cyan
}

function Write-ErrorMsg {
    param([string]$Message)
    Write-Host "[FAIL] $Message" -ForegroundColor Red
}

function Write-WarnMsg {
    param([string]$Message)
    Write-Host "[WARN] $Message" -ForegroundColor Yellow
}

function Show-Header {
    Write-Host "================================================================================" -ForegroundColor Blue
    Write-Host "  Bamodo RosterWin installer" -ForegroundColor Blue
    Write-Host "  Version: $InstallerVersion" -ForegroundColor Blue
    Write-Host "================================================================================" -ForegroundColor Blue
    Write-Host ""
}

function Test-ZabbixInstallation {
    param([string]$Path)

    $zabbixExe = Join-Path $Path "zabbix_agent2.exe"
    if (-not (Test-Path -LiteralPath $zabbixExe)) {
        Write-ErrorMsg "zabbix_agent2.exe not found in: $Path"
        Write-Info "Use -ZabbixPath to point to the Zabbix agent 2 installation directory"
        return $false
    }

    Write-Success "Zabbix agent 2 found in: $Path"
    return $true
}

# Returns the first existing path of $FileName in the folders where the release
# archive (installer\) and the repository (configs\) keep the installation files.
function Find-SourceFile {
    param([string]$FileName)

    $candidates = @(
        (Join-Path $PSScriptRoot $FileName),
        (Join-Path (Join-Path $PSScriptRoot "installer") $FileName),
        (Join-Path (Join-Path $PSScriptRoot "configs") $FileName)
    )

    foreach ($candidate in $candidates) {
        if (Test-Path -LiteralPath $candidate) {
            return $candidate
        }
    }

    return $null
}

# Stops the service when it is running. Returns $true only in that case, so the
# caller starts the service again only if it was running before.
function Stop-ZabbixService {
    $service = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
    if (-not $service) {
        Write-WarnMsg "Service '$ServiceName' not found; restart Zabbix agent 2 by hand"
        return $false
    }

    if ($service.Status -ne "Running") {
        Write-Info "Service '$ServiceName' is $($service.Status); it stays stopped"
        return $false
    }

    Write-Info "Stopping service '$ServiceName'..."
    Stop-Service -Name $ServiceName -Force -WarningAction SilentlyContinue
    $service.WaitForStatus("Stopped", [TimeSpan]::FromSeconds(30))
    Write-Success "Service stopped"
    return $true
}

function Start-ZabbixService {
    Write-Info "Starting service '$ServiceName'..."
    try {
        Start-Service -Name $ServiceName -WarningAction SilentlyContinue
        Write-Success "Service started"
    } catch {
        Write-ErrorMsg "Failed to start service '$ServiceName': $_"
        Write-Info "Check zabbix_agent2.log; a configuration error stops the agent at startup"
    }
}

# Warns when zabbix_agent2.conf has no Include directive for plugins.d.
function Test-PluginsInclude {
    param([string]$Path)

    $agentConf = Join-Path $Path "zabbix_agent2.conf"
    if (-not (Test-Path -LiteralPath $agentConf)) {
        Write-WarnMsg "zabbix_agent2.conf not found in $Path; check its Include directives by hand"
        return
    }

    $include = Select-String -LiteralPath $agentConf -Pattern '^\s*Include\s*=.*plugins\.d' -Quiet
    if ($include) {
        Write-Success "zabbix_agent2.conf includes the plugins.d folder"
    } else {
        Write-WarnMsg "zabbix_agent2.conf has no Include directive for plugins.d. Add:"
        Write-WarnMsg "  Include=.\zabbix_agent2.d\plugins.d\*.conf"
    }
}

function Install-Plugin {
    param([string]$Path)

    $sourceBinary = Find-SourceFile $PluginName
    $sourceConfig = Find-SourceFile $ConfigName
    if (-not $sourceBinary) {
        throw "Plugin binary $PluginName not found next to the installer"
    }
    if (-not $sourceConfig) {
        throw "Configuration file $ConfigName not found next to the installer"
    }

    $pluginsDir = Join-Path $Path "zabbix_agent2.d\plugins.d"
    if (-not (Test-Path -LiteralPath $pluginsDir)) {
        New-Item -ItemType Directory -Path $pluginsDir -Force | Out-Null
        Write-Success "Created directory: $pluginsDir"
    }

    $destBinary = Join-Path $Path $PluginName
    Copy-Item -LiteralPath $sourceBinary -Destination $destBinary -Force
    Write-Success "Plugin binary installed: $destBinary"

    $destConfig = Join-Path $pluginsDir $ConfigName
    if (Test-Path -LiteralPath $destConfig) {
        Copy-Item -LiteralPath $destConfig -Destination "$destConfig.bak" -Force
        Write-Info "Previous configuration saved as: $destConfig.bak"
    }
    Copy-Item -LiteralPath $sourceConfig -Destination $destConfig -Force
    Write-Success "Configuration file installed: $destConfig"

    # A second copy directly in zabbix_agent2.d would define the plugin parameters
    # twice when an Include directive covers that folder too.
    $outerConfig = Join-Path $Path "zabbix_agent2.d\$ConfigName"
    if (Test-Path -LiteralPath $outerConfig) {
        Move-Item -LiteralPath $outerConfig -Destination "$outerConfig.bak" -Force
        Write-Info "Configuration file found in zabbix_agent2.d renamed to: $outerConfig.bak"
    }

    # '$' is special in a -replace replacement string.
    $systemPath = "Plugins.BamodoSWInventory.System.Path=$destBinary".Replace('$', '$$')
    $content = Get-Content -LiteralPath $destConfig -Raw
    $content = $content -replace '(?m)^Plugins\.BamodoSWInventory\.System\.Path=[^\r\n]*', $systemPath
    Set-Content -LiteralPath $destConfig -Value $content -NoNewline -Encoding ASCII
    Write-Success "Plugins.BamodoSWInventory.System.Path set to: $destBinary"

    Test-PluginsInclude -Path $Path
}

function Uninstall-Plugin {
    param([string]$Path)

    $files = @(
        (Join-Path $Path $PluginName),
        (Join-Path $Path "zabbix_agent2.d\plugins.d\$ConfigName"),
        (Join-Path $Path "zabbix_agent2.d\$ConfigName")
    )

    foreach ($file in $files) {
        if (Test-Path -LiteralPath $file) {
            Remove-Item -LiteralPath $file -Force
            Write-Success "Removed: $file"
        }
    }
}

function Invoke-WithServiceStopped {
    param([scriptblock]$Action)

    $serviceWasRunning = Stop-ZabbixService
    Write-Host ""

    try {
        & $Action
    } finally {
        if ($serviceWasRunning) {
            Write-Host ""
            Start-ZabbixService
        }
    }
}

try {
    Show-Header

    if (-not (Test-ZabbixInstallation -Path $ZabbixPath)) {
        exit 1
    }
    Write-Host ""

    if ($Uninstall) {
        Invoke-WithServiceStopped { Uninstall-Plugin -Path $ZabbixPath }
        Write-Host ""
        Write-Success "Plugin removed. Unlink the template from the hosts in the Zabbix frontend."
    } else {
        Invoke-WithServiceStopped { Install-Plugin -Path $ZabbixPath }
        Write-Host ""
        Write-Success "Installation completed"
        Write-Host ""
        Write-Host "Next steps:" -ForegroundColor Yellow
        Write-Host "1. Import template\template_swinventory_agent2.yaml in the Zabbix frontend" -ForegroundColor Cyan
        Write-Host "2. Link 'Windows software inventory by Zabbix agent 2' to the host" -ForegroundColor Cyan
        Write-Host "3. If the service was not running, start it when ready" -ForegroundColor Cyan
    }
} catch {
    Write-Host ""
    Write-ErrorMsg "$_"
    exit 1
}

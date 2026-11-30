//go:build windows

// Package main implements Bamodo RosterWin, a Zabbix agent 2 loadable plugin
// that reports the software installed on a Windows host from the Uninstall
// registry keys.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
	"golang.zabbix.com/sdk/conf"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/plugin"
	"golang.zabbix.com/sdk/plugin/container"
	"golang.zabbix.com/sdk/zbxerr"
)

const (
	pluginName    = "BamodoSWInventory"
	pluginVersion = "2.0.2"
	description   = "Bamodo RosterWin: Windows software inventory plugin for Zabbix agent 2"
)

// Item keys registered by the plugin.
const (
	keyDiscovery  = "swinventory.software.discovery"
	keyInfo       = "swinventory.software.info"
	keyHash       = "swinventory.software.hash"
	keyHashStable = "swinventory.software.hash.stable"
	keyGet        = "swinventory.software.get"
	keyCount      = "swinventory.software.count"
)

// These variables can be set at build time with -ldflags "-X 'main.<name>=<value>'".
var (
	copyrightHolder = "bamodo"
	copyrightYear   = "2026"
	licensedTo      = ""          // printed by -V only when set
	buildDate       = "undefined" // printed by -V only when set
)

var (
	_ plugin.Exporter     = (*Inventory)(nil)
	_ plugin.Configurator = (*Inventory)(nil)
)

// Inventory implements the Zabbix agent 2 exporter and configurator.
type Inventory struct {
	plugin.Base

	// base holds the options built from the configuration file. Configure
	// replaces it while Export may read it from other goroutines.
	base  atomic.Pointer[options]
	cache *inventoryCache
}

// Export returns the value of one item key. Every key except info accepts the
// optional parameters mode, include, exclude, hidesystem, hkcu and cachettl, e.g.
// swinventory.software.discovery[mode=full,exclude=^(Security Update|Update for),cachettl=300s].
func (p *Inventory) Export(key string, params []string, _ plugin.ContextProvider) (any, error) {
	switch key {
	case keyDiscovery, keyHash, keyHashStable:
		opt := p.requestOptions(params)

		v, err := p.cache.result(kindDiscovery, opt, func(s *snapshot) (any, error) {
			return buildDiscovery(s.entries, opt)
		})
		if err != nil {
			return nil, err
		}

		d, ok := v.(discoveryResult)
		if !ok {
			return nil, errs.Wrapf(zbxerr.ErrorCannotParseResult, "cached discovery value has type %T", v)
		}

		switch key {
		case keyHash:
			return d.hash, nil
		case keyHashStable:
			return d.hashStable, nil
		default:
			return d.json, nil
		}

	case keyGet:
		opt := p.requestOptions(params)

		return p.cache.result(kindGet, opt, func(s *snapshot) (any, error) {
			return buildList(s.entries, opt)
		})

	case keyCount:
		opt := p.requestOptions(params)

		return p.cache.result(kindCount, opt, func(s *snapshot) (any, error) {
			return countEntries(s.entries, opt), nil
		})

	case keyInfo:
		return p.exportInfo(params)
	}

	return nil, errs.Wrapf(zbxerr.ErrorUnsupportedMetric, "unknown item key %q", key)
}

// Configure applies the Plugins.BamodoSWInventory.* parameters. Validate has
// already rejected invalid values, so errors here only keep the defaults.
func (p *Inventory) Configure(_ *plugin.GlobalOptions, rawOptions any) {
	cfg := newPluginConfig()

	err := conf.Unmarshal(rawOptions, &cfg)
	if err != nil {
		p.Errf("cannot unmarshal configuration, using defaults: %s", err.Error())
		cfg = newPluginConfig()
	}

	include := p.compileConfigured("IncludeRegex", cfg.Default.IncludeRegex)
	exclude := p.compileConfigured("ExcludeRegex", cfg.Default.ExcludeRegex)

	base := cfg.Default.baseOptions(include, exclude)
	p.base.Store(&base)

	p.Debugf("configuration loaded: Mode=%s CacheTTL=%s HideSystemComponents=%t IncludeHKCU=%t",
		base.Mode, base.CacheTTL, base.HideSystemComponents, base.SearchHKCU)
}

// Validate checks the Plugins.BamodoSWInventory.* parameters.
func (p *Inventory) Validate(rawOptions any) error {
	cfg := newPluginConfig()

	err := conf.Unmarshal(rawOptions, &cfg)
	if err != nil {
		return errs.Wrap(err, "failed to unmarshal configuration")
	}

	return cfg.validate()
}

func main() {
	var showHelp, showVersion bool

	flag.BoolVar(&showHelp, "h", false, "Display this help message")
	flag.BoolVar(&showVersion, "V", false, "Print program version and exit")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "%s\n\n", description)
		fmt.Fprintf(os.Stderr, "Usage of %q\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "    %s -h\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "    %s -V\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Options:\n")
		fmt.Fprintf(os.Stderr, "  -h --help                               Display this help message\n")
		fmt.Fprintf(os.Stderr, "  -V --version                            Print program version and exit\n")
	}

	flag.Parse()

	if showVersion {
		printVersion()
		os.Exit(0)
	}

	if showHelp {
		flag.Usage()
		os.Exit(0)
	}

	if err := run(); err != nil {
		// Started from a shell instead of by Zabbix agent 2: explain the setup.
		if strings.Contains(err.Error(), "no socket provided") {
			printStandaloneHelp()
			os.Exit(1)
		}

		panic(err)
	}
}

func printVersion() {
	fmt.Fprintf(os.Stdout, "================================================================================\n")
	fmt.Fprintf(os.Stdout, "  %s\n", description)
	fmt.Fprintf(os.Stdout, "  Plugin name: %s (Plugins.%s.*)\n", pluginName, pluginName)
	fmt.Fprintf(os.Stdout, "  Version: %s\n", pluginVersion)
	if buildDate != "undefined" {
		fmt.Fprintf(os.Stdout, "  Build Date: %s\n", buildDate)
	}
	fmt.Fprintf(os.Stdout, "================================================================================\n")
	fmt.Fprintf(os.Stdout, "\n")
	fmt.Fprintf(os.Stdout, "Copyright (c) %s %s\n", copyrightYear, copyrightHolder)
	fmt.Fprintf(os.Stdout, "Vendor: bamodo, https://bamodo.eu\n")
	if licensedTo != "" {
		fmt.Fprintf(os.Stdout, "Licensed to: %s\n", licensedTo)
	}
	fmt.Fprintf(os.Stdout, "\n")
	fmt.Fprintf(os.Stdout, "License: Apache License 2.0\n")
	fmt.Fprintf(os.Stdout, "This is free software: you are free to change and redistribute it.\n")
	fmt.Fprintf(os.Stdout, "There is NO WARRANTY, to the extent permitted by law.\n")
	fmt.Fprintf(os.Stdout, "\n")
	fmt.Fprintf(os.Stdout, "For license details, see LICENSE file or visit:\n")
	fmt.Fprintf(os.Stdout, "https://www.apache.org/licenses/LICENSE-2.0\n")
	fmt.Fprintf(os.Stdout, "================================================================================\n")
}

func printStandaloneHelp() {
	fmt.Fprintf(os.Stderr, "%s\n\n", description)
	fmt.Fprintf(os.Stderr, "ERROR: This plugin must be loaded by Zabbix Agent 2.\n")
	fmt.Fprintf(os.Stderr, "It cannot be executed directly.\n\n")
	fmt.Fprintf(os.Stderr, "Setup instructions:\n")
	fmt.Fprintf(os.Stderr, "1. Configure zabbix_agent2.d\\plugins.d\\bamodo-swinventory.conf:\n")
	fmt.Fprintf(os.Stderr, "   Plugins.BamodoSWInventory.System.Path=<path to this executable>\n")
	fmt.Fprintf(os.Stderr, "   Plugins.BamodoSWInventory.Default.ExcludeRegex=...\n")
	fmt.Fprintf(os.Stderr, "   (and other settings)\n\n")
	fmt.Fprintf(os.Stderr, "2. Make sure zabbix_agent2.conf includes the plugins.d directory:\n")
	fmt.Fprintf(os.Stderr, "   Include=.\\zabbix_agent2.d\\plugins.d\\*.conf\n\n")
	fmt.Fprintf(os.Stderr, "3. Restart Zabbix Agent 2 service\n\n")
	fmt.Fprintf(os.Stderr, "For help, run: %s -h\n", os.Args[0])
	fmt.Fprintf(os.Stderr, "For version info, run: %s -V\n", os.Args[0])
}

func run() error {
	p := &Inventory{cache: newInventoryCache(enumerateInstalled, time.Now)}
	base := newPluginConfig().Default.baseOptions(nil, nil)
	p.base.Store(&base)

	if err := plugin.RegisterMetrics(
		p,
		pluginName,
		keyDiscovery, "Discovery installed software (JSON LLD array with UNIQUEID).",
		keyInfo, "Get detailed info for a specific software by UNIQUEID (GUID or NAME) (JSON).",
		keyHash, "Hash (sha256) of complete discovery JSON (mode-sensitive).",
		keyHashStable, "Hash (sha256) of UNIQUEID+name+version+GUID only (mode-independent).",
		keyGet, "Get formatted list of all installed software with UNIQUEID (JSON LLD format).",
		keyCount, "Get total count of installed software (integer).",
	); err != nil {
		return errs.Wrap(err, "register metrics")
	}

	h, err := container.NewHandler(pluginName)
	if err != nil {
		return errs.Wrap(err, "failed to create handler")
	}

	p.Logger = h

	// Execute blocks until the agent stops the plugin. Nothing slow may run
	// before it: the agent expects the handshake within a few seconds.
	if err = h.Execute(); err != nil {
		return errs.Wrap(err, "failed to execute plugin handler")
	}

	return nil
}

// requestOptions returns the configured options with the item parameters applied.
func (p *Inventory) requestOptions(params []string) options {
	return p.base.Load().withParams(params)
}

// exportInfo looks up one program. A first parameter that starts with "{" is a
// GUID; any other value is a display name, with a fallback to UNIQUEID for
// programs without a GUID.
func (p *Inventory) exportInfo(params []string) (any, error) {
	if len(params) == 0 || params[0] == "" {
		return nil, errs.Wrap(zbxerr.ErrorTooFewParameters, "software identifier (UNIQUEID) parameter is required")
	}

	uniqueID := params[0]
	opt := p.requestOptions(params[1:])
	s := p.cache.snapshot(opt.SearchHKCU, opt.CacheTTL)

	found := lookupEntry(s, uniqueID)
	if found == nil || !opt.includes(*found) {
		return nil, errs.Wrapf(zbxerr.ErrorEmptyResult,
			"software with UNIQUEID %q not found or excluded by filters", uniqueID)
	}

	payload, err := json.Marshal(softwareInfo{
		GUID:            found.GUID,
		InstallDate:     found.InstallDate,
		InstallLocation: found.InstallLocation,
		Name:            found.Name,
		Publisher:       found.Publisher,
		Source:          found.Source,
		UninstallString: found.UninstallStr,
		UniqueID:        determineUniqueID(*found),
		Version:         found.Version,
	})
	if err != nil {
		return nil, errs.Wrap(err, "failed to marshal software info")
	}

	return string(payload), nil
}

func lookupEntry(s *snapshot, uniqueID string) *entry {
	if strings.HasPrefix(uniqueID, "{") {
		return s.byID[uniqueID]
	}

	found := s.byName[uniqueID]
	if found != nil {
		return found
	}

	return s.byID[uniqueID]
}

func (p *Inventory) compileConfigured(name, pattern string) *regexp.Regexp {
	if pattern == "" {
		return nil
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		p.Warningf("cannot compile %s, the filter is not applied: %s", name, err.Error())

		return nil
	}

	return re
}

// ---------------- Registry enumeration ----------------

// readSubKey reads a single registry sub-key and returns the corresponding entry.
// Uses defer for safe handle cleanup, preventing handle leaks on early returns.
func readSubKey(parent registry.Key, subName, source string) (entry, bool) {
	sk, err := registry.OpenKey(parent, subName, registry.READ)
	if err != nil {
		return entry{}, false
	}
	defer sk.Close()

	name := getSZ(sk, "DisplayName")
	if name == "" {
		return entry{}, false
	}

	e := entry{
		Name:            name,
		Version:         getSZ(sk, "DisplayVersion"),
		InstallLocation: getSZ(sk, "InstallLocation"),
		Publisher:       getSZ(sk, "Publisher"),
		UninstallStr:    getSZ(sk, "UninstallString"),
		Source:          source,
		SystemComponent: getDWORD(sk, "SystemComponent") == 1,
	}

	// InstallDate: the registry value YYYYMMDD when valid, otherwise the creation
	// date of the install folder, otherwise empty.
	e.InstallDate = registryDate(getSZ(sk, "InstallDate"))
	if e.InstallDate == "" {
		e.InstallDate = folderInstallDate(e)
	}

	// Set GUID if the subkey name is a {GUID}
	if strings.HasPrefix(subName, "{") && strings.HasSuffix(subName, "}") {
		e.GUID = subName
	}

	return e, true
}

// registryDate converts the registry InstallDate YYYYMMDD to YYYY-MM-DD and
// returns "" for any other value.
func registryDate(v string) string {
	if len(v) != 8 || !allDigits(v) {
		return ""
	}

	return v[:4] + "-" + v[4:6] + "-" + v[6:8]
}

// folderInstallDate returns the creation date of InstallLocation or, when that
// folder is not set or cannot be read, of the folder that contains the
// UninstallString executable. It returns "" when neither works.
func folderInstallDate(e entry) string {
	if e.InstallLocation != "" {
		d, err := getDirectoryCreationTime(e.InstallLocation)
		if err == nil {
			return d
		}
	}

	if e.UninstallStr == "" {
		return ""
	}

	dir, err := extractDirectoryFromUninstallString(e.UninstallStr)
	if err != nil {
		return ""
	}

	d, err := getDirectoryCreationTime(dir)
	if err != nil {
		return ""
	}

	return d
}

func enumerateInstalled(searchHKCU bool) []entry {
	out := make([]entry, 0, 256)
	paths := []struct {
		hive registry.Key
		path string
		src  string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, "HKLM64"},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`, "HKLM32"},
	}
	if searchHKCU {
		paths = append(paths, struct {
			hive registry.Key
			path string
			src  string
		}{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, "HKCU"})
	}

	for _, u := range paths {
		k, err := registry.OpenKey(u.hive, u.path, registry.READ)
		if err != nil {
			continue
		}
		names, err := k.ReadSubKeyNames(-1)
		if err != nil {
			k.Close()
			continue
		}
		for _, sub := range names {
			if e, ok := readSubKey(k, sub, u.src); ok {
				out = append(out, e)
			}
		}
		k.Close()
	}

	// Deduplicate by GUID+NAME
	type key struct{ g, n string }
	seen := map[key]bool{}
	dedup := make([]entry, 0, len(out))
	for _, e := range out {
		k := key{strings.ToUpper(e.GUID), strings.ToLower(e.Name)}
		if seen[k] {
			continue
		}
		seen[k] = true
		dedup = append(dedup, e)
	}
	return dedup
}

// getSZ returns the trimmed string value, or "" when the value is missing or
// is not a string.
func getSZ(k registry.Key, name string) string {
	s, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(s)
}

// getDWORD returns the integer value, or 0 when the value is missing or is not
// an integer.
func getDWORD(k registry.Key, name string) uint64 {
	val, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0
	}

	return val
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// extractDirectoryFromUninstallString extracts the installation directory path
// from the registry UninstallString. Used as a fallback when InstallLocation
// is not available.
//
// Parameters:
//   - uninstallStr: UninstallString value from registry
//     Examples:
//   - "C:\Program Files\Vim\vim91\uninstall-gui.exe"
//   - "C:\Program Files\ExampleApp\uninstall.exe"
//   - "\"C:\Program Files\App\uninstall.exe\" --silent"
//   - "MsiExec.exe /X{GUID}"
//
// Returns:
//   - string: Extracted directory (e.g., "C:\Program Files\App")
//   - error: if unable to extract a valid path
//
// Logic:
//  1. Skip MsiExec.exe commands (no physical paths)
//  2. Extract executable path (handles quoting)
//  3. Verify it is an absolute Windows path (C:\, D:\, \\server\)
//  4. Return the parent directory of the executable
//
// Edge cases:
//   - MsiExec.exe /X{GUID} -> error (no physical path)
//   - Quoted path: "C:\Path\file.exe" -> C:\Path
//   - Path with spaces: C:\Program Files\App\file.exe -> C:\Program Files\App
//   - Path with arguments: C:\Path\file.exe --arg -> C:\Path
//   - Relative paths -> error (unreliable)
//   - Invalid paths -> error
//   - Unclosed quotes -> falls through to unquoted path extraction
func extractDirectoryFromUninstallString(uninstallStr string) (string, error) {
	if uninstallStr == "" {
		return "", fmt.Errorf("empty uninstall string")
	}

	// Skip MsiExec commands (no physical install path)
	uninstallLower := strings.ToLower(strings.TrimSpace(uninstallStr))
	if strings.HasPrefix(uninstallLower, "msiexec") {
		return "", fmt.Errorf("msiexec command - no physical path")
	}

	// Extract the executable path (handles quoting and arguments)
	var exePath string

	// Case 1: Double-quoted path: "C:\Path\file.exe" [args...]
	if strings.HasPrefix(uninstallStr, "\"") {
		endQuote := strings.Index(uninstallStr[1:], "\"")
		if endQuote > 0 {
			exePath = uninstallStr[1 : endQuote+1]
		}
	}

	// Case 2: Unquoted path: C:\Path\file.exe [args...]
	// PROBLEM: Path may contain spaces (C:\Program Files\...)
	// SOLUTION: Search for executable extension (.exe, .bat, .cmd, .msi)
	//           and take everything up to the end of the extension
	if exePath == "" {
		// Search for common Windows executable extensions
		exts := []string{".exe", ".bat", ".cmd", ".msi"}
		bestMatch := -1
		bestExt := ""

		for _, ext := range exts {
			// Case-insensitive search
			idx := strings.Index(strings.ToLower(uninstallStr), ext)
			if idx != -1 {
				// Take the first (leftmost) match
				if bestMatch == -1 || idx < bestMatch {
					bestMatch = idx
					bestExt = ext
				}
			}
		}

		if bestMatch != -1 {
			// Extract everything up to the end of the extension
			exePath = uninstallStr[:bestMatch+len(bestExt)]
		} else {
			// Fallback: if no extension found, take everything up to the first space
			// followed by - or / (typical argument pattern: --arg, /silent)
			for i, c := range uninstallStr {
				if c == ' ' {
					// Check if the next character after space is an argument (-, /)
					if i+1 < len(uninstallStr) {
						nextChar := uninstallStr[i+1]
						if nextChar == '-' || nextChar == '/' {
							exePath = uninstallStr[:i]
							break
						}
					}
				}
			}

			// If still empty, take everything (assume no arguments)
			if exePath == "" {
				exePath = uninstallStr
			}
		}
	}

	if exePath == "" {
		return "", fmt.Errorf("could not extract executable path")
	}

	// Clean up the path
	exePath = strings.TrimSpace(exePath)

	// Verify this is an absolute Windows path (C:\, D:\, \\server\)
	// Reject relative paths (unreliable for determining install directory)
	if !filepath.IsAbs(exePath) {
		return "", fmt.Errorf("not an absolute path: %s", exePath)
	}

	// Verify this is a valid Windows path (with drive letter or UNC)
	hasWindowsDrive := len(exePath) >= 3 && exePath[1] == ':' && (exePath[2] == '\\' || exePath[2] == '/')
	hasUNCPath := strings.HasPrefix(exePath, "\\\\")
	if !hasWindowsDrive && !hasUNCPath {
		return "", fmt.Errorf("not a valid Windows path: %s", exePath)
	}

	// Extract parent directory of the executable
	// e.g.: "C:\Program Files\App\uninstall.exe" -> "C:\Program Files\App"
	dir := filepath.Dir(exePath)

	// Final validation: ensure it is not a root drive (C:\)
	// Root drive is not a valid installation directory
	if len(dir) <= 3 {
		return "", fmt.Errorf("path too short (root drive): %s", dir)
	}

	return dir, nil
}

// getDirectoryCreationTime returns the creation date of a directory/file
// in ISO 8601 format (YYYY-MM-DD). Used as a fallback when the registry
// does not contain the InstallDate field.
//
// Parameters:
//   - path: Directory or file path (e.g., InstallLocation from registry)
//
// Returns:
//   - string: Date in ISO 8601 format (e.g., "2025-01-15")
//   - error: nil on success, error if path is invalid or inaccessible
//
// Edge cases:
//   - Empty path -> error
//   - Non-existent path -> error
//   - Path without permissions -> error
//   - Path with spaces/special chars -> handled correctly
//   - UNC paths (\\server\share) -> handled correctly
//   - Relative paths -> converted to absolute
//
// Performance:
//   - Lightweight operation: single GetFileInformationByHandle syscall
//   - No filesystem scans
//   - No directory content reading
func getDirectoryCreationTime(path string) (string, error) {
	// Validate input
	if path == "" {
		return "", fmt.Errorf("empty path")
	}

	// Clean the path and convert to absolute (also handles relative paths)
	cleanPath := filepath.Clean(path)
	absPath, err := filepath.Abs(cleanPath)
	if err != nil {
		// If Abs fails, use the original clean path
		absPath = cleanPath
	}

	// Verify path exists (avoids cryptic CreateFile errors)
	fi, err := os.Stat(absPath)
	if err != nil {
		return "", err
	}

	// Extract creation time from Windows file attributes.
	// On Windows, os.Stat() populates Sys() with *syscall.Win32FileAttributeData.
	sysData, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		// Unlikely fallback (only if not on Windows, but the build tag guarantees Windows)
		return "", fmt.Errorf("failed to get Windows file attributes")
	}

	// Convert FILETIME (Windows epoch: 1601-01-01) to Unix time.
	// syscall.Filetime.Nanoseconds() handles the conversion.
	creationTime := time.Unix(0, sysData.CreationTime.Nanoseconds())

	// Format as ISO 8601 date-only (consistent with registry InstallDate format)
	return creationTime.Format("2006-01-02"), nil
}

package main

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/zbxerr"
)

// Discovery modes accepted by Plugins.BamodoSWInventory.Default.Mode and by the mode item parameter.
const (
	modeRapid = "rapid"
	modeFull  = "full"
)

const defaultCacheTTLSeconds = 300

// pluginConfig mirrors the Plugins.BamodoSWInventory.* parameters. System.Path is
// handled by Zabbix agent 2 and is not part of the structure.
type pluginConfig struct {
	Default defaultConfig `conf:"optional"`
}

type defaultConfig struct {
	Mode                 string `conf:"optional"`
	IncludeRegex         string `conf:"optional"`
	ExcludeRegex         string `conf:"optional"`
	IncludeHKCU          bool   `conf:"optional"`
	CacheTTL             int    `conf:"optional,range=1:3600"`
	HideSystemComponents bool   `conf:"optional"`
}

// options are the effective filters and cache lifetime of one request.
type options struct {
	Mode                 string
	Include              *regexp.Regexp
	Exclude              *regexp.Regexp
	SearchHKCU           bool
	CacheTTL             time.Duration
	HideSystemComponents bool
}

// entry is one program read from an Uninstall registry subkey.
type entry struct {
	Name, Version, InstallDate, InstallLocation, Publisher, UninstallStr, GUID, Source string
	SystemComponent                                                                    bool
}

// newPluginConfig returns the configuration used for every parameter that the
// configuration file omits. conf.Unmarshal only assigns the parameters present in
// the file, so unmarshalling into this value keeps these defaults; a conf
// "default=" tag would not apply when the whole Default section is missing.
func newPluginConfig() pluginConfig {
	return pluginConfig{
		Default: defaultConfig{
			Mode:                 modeRapid,
			CacheTTL:             defaultCacheTTLSeconds,
			HideSystemComponents: true,
		},
	}
}

// baseOptions converts the configuration into request options. The regular
// expressions are compiled once by the caller.
func (c defaultConfig) baseOptions(include, exclude *regexp.Regexp) options {
	mode := c.Mode
	if mode != modeFull {
		mode = modeRapid
	}

	ttl := time.Duration(c.CacheTTL) * time.Second
	if ttl <= 0 {
		ttl = defaultCacheTTLSeconds * time.Second
	}

	return options{
		Mode:                 mode,
		Include:              include,
		Exclude:              exclude,
		SearchHKCU:           c.IncludeHKCU,
		CacheTTL:             ttl,
		HideSystemComponents: c.HideSystemComponents,
	}
}

// withParams applies item key parameters of the form name=value on top of o.
// Unknown names, parameters without "=", empty or invalid regular expressions and
// invalid durations leave the configured value in place.
func (o options) withParams(params []string) options {
	for _, param := range params {
		k, v, ok := strings.Cut(param, "=")
		if !ok {
			continue
		}

		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "mode":
			if v == modeFull || v == modeRapid {
				o.Mode = v
			}
		case "include":
			o.Include = cmp.Or(compileOptional(v), o.Include)
		case "exclude":
			o.Exclude = cmp.Or(compileOptional(v), o.Exclude)
		case "hkcu", "searchhkcu":
			o.SearchHKCU = parseFlag(v)
		case "cachettl":
			o.CacheTTL = parseTTL(v, o.CacheTTL)
		case "hidesystemcomponents", "hidesystem":
			o.HideSystemComponents = parseFlag(v)
		}
	}

	return o
}

// compileOptional returns nil for an empty pattern, because an empty regular
// expression matches every name and would hide all software when used as exclude.
func compileOptional(pattern string) *regexp.Regexp {
	if pattern == "" {
		return nil
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}

	return re
}

// parseTTL returns the Go duration in v, or fallback when v is not a valid,
// non-negative duration.
func parseTTL(v string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return fallback
	}

	return d
}

func parseFlag(v string) bool {
	return v == "1" || strings.EqualFold(v, "true")
}

// resultKey identifies the result of one request kind under these options. The
// cache lifetime is not part of the key: it decides how old a result may be, not
// what it contains.
func (o options) resultKey(kind string) string {
	var b strings.Builder

	b.WriteString(kind)
	b.WriteByte(0)
	b.WriteString(o.Mode)
	b.WriteByte(0)
	b.WriteString(patternOf(o.Include))
	b.WriteByte(0)
	b.WriteString(patternOf(o.Exclude))
	b.WriteByte(0)
	b.WriteString(strconv.FormatBool(o.SearchHKCU))
	b.WriteByte(0)
	b.WriteString(strconv.FormatBool(o.HideSystemComponents))

	return b.String()
}

func patternOf(re *regexp.Regexp) string {
	if re == nil {
		return ""
	}

	return re.String()
}

// includes reports whether e passes the filters, in the order system
// component, include, exclude.
func (o options) includes(e entry) bool {
	if o.HideSystemComponents && e.SystemComponent {
		return false
	}

	if o.Include != nil && !o.Include.MatchString(e.Name) {
		return false
	}

	return o.Exclude == nil || !o.Exclude.MatchString(e.Name)
}

// determineUniqueID returns the GUID when the Uninstall subkey is a {GUID},
// otherwise the display name. The template uses it in item prototype keys, so
// the history of a program survives version upgrades that keep the GUID.
func determineUniqueID(e entry) string {
	if e.GUID != "" {
		return e.GUID
	}

	return e.Name
}

// validate rejects a configuration that Zabbix agent 2 must not load.
func (c pluginConfig) validate() error {
	switch c.Default.Mode {
	case "", modeRapid, modeFull:
	default:
		return errs.Wrapf(zbxerr.ErrorInvalidConfiguration,
			"invalid Mode %q, must be 'rapid' or 'full'", c.Default.Mode)
	}

	_, err := regexp.Compile(c.Default.IncludeRegex)
	if err != nil {
		return errs.Wrap(err, "invalid IncludeRegex")
	}

	_, err = regexp.Compile(c.Default.ExcludeRegex)
	if err != nil {
		return errs.Wrap(err, "invalid ExcludeRegex")
	}

	return nil
}

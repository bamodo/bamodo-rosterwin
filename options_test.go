package main

import (
	"regexp"
	"testing"
	"time"

	"golang.zabbix.com/sdk/conf"
)

func unmarshalConfig(t *testing.T, text string) pluginConfig {
	t.Helper()

	cfg := newPluginConfig()
	if err := conf.Unmarshal([]byte(text), &cfg); err != nil {
		t.Fatalf("conf.Unmarshal(%q): %s", text, err.Error())
	}

	return cfg
}

func TestConfigDefaults(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		wantHide bool
		wantMode string
		wantTTL  int
	}{
		{"+valid", "", true, modeRapid, 300},
		{"+systemPathOnly", "System.Path=C:\\plugin.exe\n", true, modeRapid, 300},
		{"+otherDefaultSet", "Default.Mode=full\n", true, modeFull, 300},
		{"+hideDisabled", "Default.HideSystemComponents=false\n", false, modeRapid, 300},
		{"+ttlSet", "Default.CacheTTL=60\n", true, modeRapid, 60},
		{"+removedTimeoutIgnored", "Timeout=10\n", true, modeRapid, 300},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := unmarshalConfig(t, tt.text)

			if cfg.Default.HideSystemComponents != tt.wantHide {
				t.Errorf("HideSystemComponents = %t, want %t", cfg.Default.HideSystemComponents, tt.wantHide)
			}
			if cfg.Default.Mode != tt.wantMode {
				t.Errorf("Mode = %q, want %q", cfg.Default.Mode, tt.wantMode)
			}
			if cfg.Default.CacheTTL != tt.wantTTL {
				t.Errorf("CacheTTL = %d, want %d", cfg.Default.CacheTTL, tt.wantTTL)
			}
		})
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		text    string
		wantErr bool
	}{
		{"", false},
		{"Default.Mode=rapid\n", false},
		{"Default.Mode=fast\n", true},
		{"Default.ExcludeRegex=^(Update\n", true},
		{"Default.IncludeRegex=[\n", true},
	}

	for _, tt := range tests {
		err := unmarshalConfig(t, tt.text).validate()
		if (err != nil) != tt.wantErr {
			t.Errorf("validate(%q) error = %v, wantErr %t", tt.text, err, tt.wantErr)
		}
	}

	cfg := newPluginConfig()
	if err := conf.Unmarshal([]byte("Default.CacheTTL=0\n"), &cfg); err == nil {
		t.Error("CacheTTL=0 accepted, want a range error")
	}
}

func TestWithParams(t *testing.T) {
	base := newPluginConfig().Default.baseOptions(nil, regexp.MustCompile("^Update"))

	got := base.withParams([]string{
		"mode=full", "exclude=^Driver", "hidesystem=false", "HKCU=1", "cachettl=30s", "noequals", "unknown=x",
	})
	if got.Mode != modeFull || got.HideSystemComponents || !got.SearchHKCU || got.CacheTTL != 30*time.Second {
		t.Errorf("withParams = %+v", got)
	}
	if got.Exclude.String() != "^Driver" {
		t.Errorf("exclude = %q, want ^Driver", got.Exclude.String())
	}

	kept := base.withParams([]string{"mode=fast", "exclude=", "include=[", "cachettl=300"})
	if kept.Mode != modeRapid || kept.Exclude.String() != "^Update" || kept.Include != nil ||
		kept.CacheTTL != defaultCacheTTLSeconds*time.Second {
		t.Errorf("invalid parameters changed the configured options: %+v", kept)
	}
}

func TestResultKey(t *testing.T) {
	base := newPluginConfig().Default.baseOptions(nil, nil)

	a := base.withParams([]string{"exclude=^A"}).resultKey(kindCount)
	b := base.withParams([]string{"exclude=^B"}).resultKey(kindCount)
	if a == b {
		t.Error("different exclude parameters produced the same key")
	}

	if base.resultKey(kindCount) == base.resultKey(kindGet) {
		t.Error("different kinds produced the same key")
	}

	if base.withParams([]string{"cachettl=10s"}).resultKey(kindCount) != base.resultKey(kindCount) {
		t.Error("cachettl changed the key")
	}
}

func TestIncludes(t *testing.T) {
	opt := options{
		HideSystemComponents: true,
		Include:              regexp.MustCompile("^Micro"),
		Exclude:              regexp.MustCompile("Update"),
	}

	tests := []struct {
		e    entry
		want bool
	}{
		{entry{Name: "Microsoft Edge"}, true},
		{entry{Name: "Microsoft Edge", SystemComponent: true}, false},
		{entry{Name: "Microsoft Update Health Tools"}, false},
		{entry{Name: "7-Zip"}, false},
	}

	for _, tt := range tests {
		if got := opt.includes(tt.e); got != tt.want {
			t.Errorf("includes(%q, system=%t) = %t, want %t", tt.e.Name, tt.e.SystemComponent, got, tt.want)
		}
	}
}

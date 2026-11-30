package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

var sampleEntries = []entry{
	{Name: "Zeta", Version: "1.0", Publisher: "Z Corp", InstallDate: "2026-11-01", Source: "HKLM64"},
	{Name: "Alpha", Version: "2.1", GUID: "{A1}", Publisher: "A Corp", Source: "HKLM32"},
	{Name: "Hidden", Version: "1", SystemComponent: true, Source: "HKLM64"},
}

func TestBuildDiscoveryStableHashIgnoresMode(t *testing.T) {
	rapid := newPluginConfig().Default.baseOptions(nil, nil)
	full := rapid.withParams([]string{"mode=full"})

	r, err := buildDiscovery(sampleEntries, rapid)
	if err != nil {
		t.Fatal(err)
	}

	f, err := buildDiscovery(sampleEntries, full)
	if err != nil {
		t.Fatal(err)
	}

	if r.hash == f.hash {
		t.Error("full hash does not depend on the mode")
	}

	if r.hashStable != f.hashStable {
		t.Error("stable hash depends on the mode")
	}

	// The stable hash keeps the format of earlier releases: UNIQUEID, name,
	// version and GUID of each sorted row, each followed by a NUL byte.
	want := sha256.Sum256([]byte("{A1}\x00Alpha\x002.1\x00{A1}\x00Zeta\x00Zeta\x001.0\x00\x00"))
	if r.hashStable != hex.EncodeToString(want[:]) {
		t.Errorf("stable hash = %s, want %s", r.hashStable, hex.EncodeToString(want[:]))
	}

	if strings.Contains(r.json, "Hidden") {
		t.Error("system component listed although HideSystemComponents is true")
	}

	if !strings.Contains(f.json, `"{#PUBLISHER}":"A Corp"`) || strings.Contains(r.json, "{#PUBLISHER}") {
		t.Error("publisher field does not follow the mode")
	}
}

func TestBuildListAndCount(t *testing.T) {
	opt := newPluginConfig().Default.baseOptions(nil, nil).withParams([]string{"hidesystem=false"})

	list, err := buildList(sampleEntries, opt)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(list, `{"data":[{"UNIQUEID":"{A1}","NAME":"Alpha"`) {
		t.Errorf("list is not sorted by name: %s", list)
	}

	if n := countEntries(sampleEntries, opt); n != 3 {
		t.Errorf("count = %d, want 3", n)
	}
}

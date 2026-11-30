package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"golang.zabbix.com/sdk/errs"
)

// Result kinds stored in the inventory cache. hash and hash.stable are derived
// from the discovery result, so they share its kind.
const (
	kindDiscovery = "discovery"
	kindGet       = "get"
	kindCount     = "count"
)

// lldPayload is the Zabbix LLD JSON wrapper: {"data": [...]}.
type lldPayload[T any] struct {
	Data []T `json:"data"`
}

// lldRow is one discovery row. Fields are in alphabetical order of their JSON
// names, which keeps the output identical to the earlier map-based encoding.
type lldRow struct {
	GUID            string `json:"{#GUID}"`
	InstallDate     string `json:"{#INSTALLDATE},omitempty"`
	InstallLocation string `json:"{#INSTALLLOCATION},omitempty"`
	Name            string `json:"{#NAME}"`
	Publisher       string `json:"{#PUBLISHER},omitempty"`
	Source          string `json:"{#SOURCE},omitempty"`
	UninstallStr    string `json:"{#UNINSTALLSTR},omitempty"`
	UniqueID        string `json:"{#UNIQUEID}"`
	Version         string `json:"{#VERSION}"`
}

type softwareItem struct {
	UniqueID        string `json:"UNIQUEID"`
	Name            string `json:"NAME"`
	Version         string `json:"VERSION"`
	GUID            string `json:"GUID"`
	Publisher       string `json:"PUBLISHER"`
	InstallDate     string `json:"INSTALLDATE"`
	InstallLocation string `json:"INSTALLLOCATION"`
	UninstallString string `json:"UNINSTALLSTRING"`
	Source          string `json:"SOURCE"`
	SystemComponent bool   `json:"SYSTEMCOMPONENT"`
}

// softwareInfo is the swinventory.software.info value. Fields are in
// alphabetical order of their JSON names, as in the earlier map-based encoding.
type softwareInfo struct {
	GUID            string `json:"guid"`
	InstallDate     string `json:"installdate"`
	InstallLocation string `json:"installlocation"`
	Name            string `json:"name"`
	Publisher       string `json:"publisher"`
	Source          string `json:"source"`
	UninstallString string `json:"uninstallstring"`
	UniqueID        string `json:"uniqueid"`
	Version         string `json:"version"`
}

type discoveryResult struct {
	json       string
	hash       string
	hashStable string
}

// buildDiscovery returns the discovery JSON, its SHA-256 and the stable hash.
func buildDiscovery(ents []entry, opt options) (discoveryResult, error) {
	rows := make([]lldRow, 0, len(ents))

	for _, e := range ents {
		if !opt.includes(e) {
			continue
		}

		row := lldRow{
			UniqueID: determineUniqueID(e),
			Name:     e.Name,
			Version:  e.Version,
			GUID:     e.GUID,
		}
		if opt.Mode == modeFull {
			row.InstallDate = e.InstallDate
			row.Publisher = e.Publisher
			row.InstallLocation = e.InstallLocation
			row.Source = e.Source
			row.UninstallStr = e.UninstallStr
		}

		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b lldRow) int {
		return cmp.Or(
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Version, b.Version),
			cmp.Compare(a.GUID, b.GUID),
		)
	})

	payload, err := json.Marshal(lldPayload[lldRow]{Data: rows})
	if err != nil {
		return discoveryResult{}, errs.Wrap(err, "failed to marshal discovery JSON")
	}

	full := sha256.Sum256(payload)

	// The stable hash covers only the fields that rapid and full mode share, so
	// it does not change with the mode. A NUL byte separates the fields.
	stable := sha256.New()
	for _, row := range rows {
		for _, field := range []string{row.UniqueID, row.Name, row.Version, row.GUID} {
			stable.Write([]byte(field))
			stable.Write([]byte{0})
		}
	}

	return discoveryResult{
		json:       string(payload),
		hash:       hex.EncodeToString(full[:]),
		hashStable: hex.EncodeToString(stable.Sum(nil)),
	}, nil
}

func buildList(ents []entry, opt options) (string, error) {
	items := make([]softwareItem, 0, len(ents))

	for _, e := range ents {
		if !opt.includes(e) {
			continue
		}

		items = append(items, softwareItem{
			UniqueID:        determineUniqueID(e),
			Name:            e.Name,
			Version:         e.Version,
			GUID:            e.GUID,
			Publisher:       e.Publisher,
			InstallDate:     e.InstallDate,
			InstallLocation: e.InstallLocation,
			UninstallString: e.UninstallStr,
			Source:          e.Source,
			SystemComponent: e.SystemComponent,
		})
	}

	slices.SortStableFunc(items, func(a, b softwareItem) int {
		return cmp.Compare(a.Name, b.Name)
	})

	payload, err := json.Marshal(lldPayload[softwareItem]{Data: items})
	if err != nil {
		return "", errs.Wrap(err, "failed to marshal software list")
	}

	return string(payload), nil
}

func countEntries(ents []entry, opt options) int {
	n := 0

	for _, e := range ents {
		if opt.includes(e) {
			n++
		}
	}

	return n
}

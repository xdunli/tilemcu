//go:build !js

package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Device support status grades are defined in chip_catalog.go so browser/WASM builds share them.

// DeviceRecord is one row in assets/device_db.json (schemaVersion 1).
// It is intentionally independent from ChipSpec so importers (CMSIS-Pack,
// Arduino core, LCSC/立创EDA BOM) can populate metadata without pretending a
// driver exists.
type DeviceRecord struct {
	Name          string   `json:"name"`
	Kind          string   `json:"kind,omitempty"` // mcu (default) or module/sensor/part
	Vendor        string   `json:"vendor,omitempty"`
	Family        string   `json:"family,omitempty"`
	Core          string   `json:"core,omitempty"`
	Package       string   `json:"package,omitempty"`
	ClockMHz      int      `json:"clockMHz,omitempty"`
	FlashKB       int      `json:"flashKB,omitempty"`
	RAMKB         int      `json:"ramKB,omitempty"`
	Pins          []string `json:"pins,omitempty"`
	UART          []string `json:"uart,omitempty"`
	I2C           []string `json:"i2c,omitempty"`
	SPI           []string `json:"spi,omitempty"`
	Timers        []string `json:"timers,omitempty"`
	ADC           []string `json:"adc,omitempty"`
	HasPWM        bool     `json:"hasPWM,omitempty"`
	HasEXTI       bool     `json:"hasEXTI,omitempty"`
	HasRadio      bool     `json:"hasRadio,omitempty"`
	Status        string   `json:"status"`
	ExportTargets []string `json:"exportTargets,omitempty"`
	OfficialSDK   string   `json:"officialSdk,omitempty"`
	Datasheet     string   `json:"datasheet,omitempty"`
	Source        string   `json:"source,omitempty"`
	Note          string   `json:"note,omitempty"`
	ProtocolLevel string   `json:"protocolLevel,omitempty"`
	VerifiedOnHW  bool     `json:"verifiedOnHardware,omitempty"`
}

// DeviceDBFile is the on-disk/embedded format. SchemaVersion guards future
// migrations; Updated is an ISO date for human review.
type DeviceDBFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	Updated       string         `json:"updated"`
	Description   string         `json:"description,omitempty"`
	Entries       []DeviceRecord `json:"entries"`
}

var embeddedDeviceDB = mustDesktopResourceBytes("catalogs/device_db.json.gz")

var (
	deviceDBOnce   sync.Once
	deviceDBCache  DeviceDBFile
	deviceDBErr    error
	deviceDBByName map[string]DeviceRecord
)

func loadDeviceDB() DeviceDBFile {
	deviceDBOnce.Do(func() {
		if err := json.Unmarshal(embeddedDeviceDB, &deviceDBCache); err != nil {
			deviceDBErr = fmt.Errorf("parse embedded device_db.json: %w", err)
			deviceDBCache = DeviceDBFile{SchemaVersion: 1}
		}
		deviceDBByName = make(map[string]DeviceRecord, len(deviceDBCache.Entries))
		for _, rec := range deviceDBCache.Entries {
			key := normalizeChipToken(rec.Name)
			if key == "" {
				continue
			}
			if _, exists := deviceDBByName[key]; !exists {
				deviceDBByName[key] = rec
			}
		}
	})
	return deviceDBCache
}

func deviceDBRecords() []DeviceRecord {
	return append([]DeviceRecord(nil), loadDeviceDB().Entries...)
}

func deviceDBRecordFor(name string) (DeviceRecord, bool) {
	loadDeviceDB()
	key := normalizeChipToken(name)
	if key == "" {
		return DeviceRecord{}, false
	}
	rec, ok := deviceDBByName[key]
	return rec, ok
}

func (r DeviceRecord) normalizedKind() string {
	k := strings.ToLower(strings.TrimSpace(r.Kind))
	if k == "" {
		return "mcu"
	}
	return k
}

// toChipSpec converts a firmware-ready MCU record into the editor ChipSpec.
// selection_only/unsupported records deliberately return nil: they must not
// enter the curated supported list.
func (r DeviceRecord) toChipSpec() *ChipSpec {
	if strings.TrimSpace(r.Name) == "" || r.normalizedKind() != "mcu" {
		return nil
	}
	if r.Status != DeviceStatusPorted && r.Status != DeviceStatusVerified {
		return nil
	}
	core := strings.TrimSpace(r.Core)
	if core == "" {
		return nil
	}
	c := &ChipSpec{
		Name:          strings.TrimSpace(r.Name),
		Vendor:        strings.TrimSpace(r.Vendor),
		Core:          core,
		Family:        strings.TrimSpace(r.Family),
		Package:       strings.TrimSpace(r.Package),
		FlashKB:       r.FlashKB,
		RAMKB:         r.RAMKB,
		Pins:          append([]string(nil), r.Pins...),
		UART:          append([]string(nil), r.UART...),
		I2C:           append([]string(nil), r.I2C...),
		SPI:           append([]string(nil), r.SPI...),
		Timers:        append([]string(nil), r.Timers...),
		ADC:           append([]string(nil), r.ADC...),
		HasPWM:        r.HasPWM,
		HasEXTI:       r.HasEXTI,
		HasRadio:      r.HasRadio,
		Note:          r.Note,
		SupportStatus: r.Status,
		DefaultBus:    map[string]string{},
	}
	if c.Note == "" {
		if r.ClockMHz > 0 {
			c.Note = fmt.Sprintf("%s · %s · %d MHz · %s", c.Family, c.Vendor, r.ClockMHz, formatChipMemory(c.FlashKB, c.RAMKB))
		} else {
			c.Note = fmt.Sprintf("%s · %s", c.Family, c.Vendor)
		}
	}
	if len(c.UART) > 0 {
		c.DefaultBus["instance.uart"] = c.UART[0]
	}
	if len(c.I2C) > 0 {
		c.DefaultBus["instance.i2c"] = c.I2C[0]
	}
	if len(c.SPI) > 0 {
		c.DefaultBus["instance.spi"] = c.SPI[0]
	}
	if len(c.Timers) > 0 {
		c.DefaultBus["instance.timer"] = c.Timers[0]
	}
	if len(c.ADC) > 0 {
		c.DefaultBus["instance.adc"] = c.ADC[0]
	}
	return c
}

// ChipSupportInfo returns the effective support grade and any external
// database record. Unknown names are unsupported; catalog-only models are
// selection_only unless a stronger record was explicitly imported as a
// ported/verified chip.
func ChipSupportInfo(name string) (string, *DeviceRecord, *ChipSpec) {
	chip := ChipByName(name)
	var recCopy *DeviceRecord
	if rec, ok := deviceDBRecordFor(name); ok {
		rc := rec
		recCopy = &rc
		if rec.Status == DeviceStatusPorted || rec.Status == DeviceStatusVerified {
			return rec.Status, recCopy, chip
		}
	}
	if chip == nil {
		return DeviceStatusUnsupported, recCopy, nil
	}
	status := strings.TrimSpace(chip.SupportStatus)
	if status == "" {
		status = DeviceStatusSelectionOnly
		if chipByName[strings.ToLower(strings.TrimSpace(chip.Name))] != nil {
			// Curated chips live in chipByName; catalog-only chips do not.
			status = DeviceStatusPorted
		}
	}
	if recCopy != nil && recCopy.Status != "" {
		// An explicit import record can upgrade catalog-only metadata to a
		// stronger (ported/verified) grade, but never downgrade curated ones
		// to selection_only silently.
		if status == DeviceStatusSelectionOnly && (recCopy.Status == DeviceStatusPorted || recCopy.Status == DeviceStatusVerified) {
			status = recCopy.Status
		}
	}
	return status, recCopy, chip
}

func ChipSupportStatus(name string) string {
	status, _, _ := ChipSupportInfo(name)
	return status
}

func isValidDeviceStatus(s string) bool {
	for _, v := range validDeviceStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// ValidateDeviceDB checks the schema invariants that keep the coverage report
// honest: known statuses, unique names, no "verified" claim without evidence
// markers, and non-verified chips not advertised as firmware-ready.
func ValidateDeviceDB(db DeviceDBFile) []string {
	var problems []string
	if db.SchemaVersion <= 0 {
		problems = append(problems, "schemaVersion must be >= 1")
	}
	seen := map[string]bool{}
	for i, rec := range db.Entries {
		name := strings.TrimSpace(rec.Name)
		if name == "" {
			problems = append(problems, fmt.Sprintf("entries[%d]: empty name", i))
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			problems = append(problems, fmt.Sprintf("%s: duplicate name", name))
		}
		seen[key] = true
		if !isValidDeviceStatus(rec.Status) {
			problems = append(problems, fmt.Sprintf("%s: invalid status %q", name, rec.Status))
		}
		if rec.Status == DeviceStatusVerified && !rec.VerifiedOnHW && strings.TrimSpace(rec.ProtocolLevel) == "" {
			problems = append(problems, fmt.Sprintf("%s: verified status needs verification evidence", name))
		}
		if rec.Status == DeviceStatusPorted || rec.Status == DeviceStatusVerified {
			if strings.TrimSpace(rec.Core) == "" {
				problems = append(problems, fmt.Sprintf("%s: %s record missing core", name, rec.Status))
			}
			if rec.normalizedKind() == "mcu" && len(rec.Pins) == 0 {
				problems = append(problems, fmt.Sprintf("%s: %s MCU record missing pins", name, rec.Status))
			}
		}
		if rec.Status == DeviceStatusUnsupported && strings.TrimSpace(rec.Note) == "" {
			problems = append(problems, fmt.Sprintf("%s: unsupported record should explain why", name))
		}
	}
	return problems
}

// DeviceDBStatusCounts returns deterministic status counts for dashboard/UI.
func DeviceDBStatusCounts() map[string]int {
	counts := map[string]int{}
	for _, s := range validDeviceStatuses {
		counts[s] = 0
	}
	for _, rec := range loadDeviceDB().Entries {
		counts[rec.Status]++
	}
	return counts
}

func sortedDeviceDBVendors() []string {
	set := map[string]bool{}
	for _, rec := range loadDeviceDB().Entries {
		if v := strings.TrimSpace(rec.Vendor); v != "" {
			set[v] = true
		}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

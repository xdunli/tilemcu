//go:build !js

package app

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Importers for the versioned external device database. Imported metadata is
// always selection_only: having a name in a CMSIS-Pack, Arduino boards.txt or
// LCSC BOM never proves a TileMCU BSP/driver exists. A human/verified port can
// later upgrade a record to ported/verified.

type pdscMemory struct {
	Name string `xml:"name,attr"`
	Size string `xml:"size,attr"`
}

type pdscDevice struct {
	DName    string       `xml:"Dname,attr"`
	DNameAlt string       `xml:"DName,attr"`
	DVariant string       `xml:"Dvariant,attr"`
	DCore    string       `xml:"Dcore,attr"`
	DCoreAlt string       `xml:"DCore,attr"`
	DVendor  string       `xml:"Dvendor,attr"`
	DFamily  string       `xml:"Dfamily,attr"`
	Memories []pdscMemory `xml:"memory"`
}

type pdscFamily struct {
	DName     string       `xml:"Dname,attr"`
	DFamily   string       `xml:"Dfamily,attr"`
	DCore     string       `xml:"Dcore,attr"`
	Devices   []pdscDevice `xml:"device"`
	SubFamily []struct {
		DName   string       `xml:"Dname,attr"`
		DCore   string       `xml:"Dcore,attr"`
		Devices []pdscDevice `xml:"device"`
	} `xml:"subFamily"`
}

type pdscPackage struct {
	Vendor  string `xml:"vendor"`
	Name    string `xml:"name"`
	URL     string `xml:"url"`
	Devices struct {
		Families []pdscFamily `xml:"family"`
		Devices  []pdscDevice `xml:"device"`
	} `xml:"devices"`
}

func parsePDSCSize(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	mult := int64(1)
	upper := strings.ToUpper(v)
	switch {
	case strings.HasSuffix(upper, "KB"):
		mult = 1024
		v = strings.TrimSpace(v[:len(v)-2])
	case strings.HasSuffix(upper, "MB"):
		mult = 1024 * 1024
		v = strings.TrimSpace(v[:len(v)-2])
	case strings.HasSuffix(upper, "K"):
		mult = 1024
		v = strings.TrimSpace(v[:len(v)-1])
	case strings.HasSuffix(upper, "M"):
		mult = 1024 * 1024
		v = strings.TrimSpace(v[:len(v)-1])
	}
	n, err := strconv.ParseInt(v, 0, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return int((n * mult) / 1024)
}

func pdscCoreKind(core string) string {
	c := strings.TrimSpace(core)
	if c == "" {
		return ""
	}
	low := strings.ToLower(c)
	if strings.HasPrefix(low, "arm ") {
		return "ARM " + strings.TrimSpace(c[4:])
	}
	if strings.HasPrefix(low, "cortex-") {
		return "ARM " + c
	}
	if strings.Contains(low, "cortex") {
		return c
	}
	return c
}

func pdscDeviceRecord(vendor, packName, packURL string, fam pdscFamily, d pdscDevice) DeviceRecord {
	name := strings.TrimSpace(d.DName)
	if name == "" {
		name = strings.TrimSpace(d.DNameAlt)
	}
	if name == "" {
		name = strings.TrimSpace(d.DVariant)
	}
	if name == "" {
		return DeviceRecord{}
	}
	core := pdscCoreKind(d.DCore)
	if core == "" {
		core = pdscCoreKind(d.DCoreAlt)
	}
	if core == "" {
		core = pdscCoreKind(fam.DCore)
	}
	devVendor := strings.TrimSpace(d.DVendor)
	if devVendor == "" {
		devVendor = strings.TrimSpace(vendor)
	}
	if idx := strings.Index(devVendor, ":"); idx > 0 {
		devVendor = devVendor[:idx]
	}
	family := strings.TrimSpace(d.DFamily)
	if family == "" {
		family = strings.TrimSpace(fam.DName)
	}
	if family == "" {
		family = strings.TrimSpace(fam.DFamily)
	}
	flashKB, ramKB := 0, 0
	for _, mem := range d.Memories {
		n := parsePDSCSize(mem.Size)
		if n == 0 {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(mem.Name)) {
		case "IROM1", "ROM", "IROM":
			if flashKB == 0 {
				flashKB = n
			}
		case "IRAM1", "RAM", "IRAM":
			if ramKB == 0 {
				ramKB = n
			}
		}
	}
	note := fmt.Sprintf("CMSIS-Pack import from %s", strings.TrimSpace(packName))
	if family != "" || core != "" {
		note += fmt.Sprintf(" (%s / %s)", family, core)
	}
	record := DeviceRecord{
		Name:        name,
		Kind:        "mcu",
		Vendor:      devVendor,
		Family:      family,
		Core:        core,
		FlashKB:     flashKB,
		RAMKB:       ramKB,
		Status:      DeviceStatusSelectionOnly,
		OfficialSDK: strings.TrimSpace(packURL),
		Source:      "cmsis-pack:" + strings.TrimSpace(packName),
		Note:        note,
	}
	return record
}

// ParseCMSISPackPDSC imports MCU names, cores and memory sizes from a CMSIS
// Pack Description (.pdsc) XML file. It is deliberately conservative: records
// are selection_only because a device-support pack is not a TileMCU BSP.
func ParseCMSISPackPDSC(data []byte) ([]DeviceRecord, error) {
	var pkg pdscPackage
	decoder := xml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&pkg); err != nil {
		return nil, fmt.Errorf("parse CMSIS-Pack PDSC: %w", err)
	}
	vendor := strings.TrimSpace(pkg.Vendor)
	packName := strings.TrimSpace(pkg.Name)
	if packName == "" {
		packName = "CMSIS-Pack"
	}
	out := make([]DeviceRecord, 0, 64)
	for _, fam := range pkg.Devices.Families {
		for _, d := range fam.Devices {
			if rec := pdscDeviceRecord(vendor, packName, pkg.URL, fam, d); rec.Name != "" {
				out = append(out, rec)
			}
		}
		for _, sub := range fam.SubFamily {
			subFam := fam
			if sub.DName != "" {
				subFam.DName = sub.DName
			}
			if sub.DCore != "" {
				subFam.DCore = sub.DCore
			}
			for _, d := range sub.Devices {
				if rec := pdscDeviceRecord(vendor, packName, pkg.URL, subFam, d); rec.Name != "" {
					out = append(out, rec)
				}
			}
		}
	}
	for _, d := range pkg.Devices.Devices {
		if rec := pdscDeviceRecord(vendor, packName, pkg.URL, pdscFamily{}, d); rec.Name != "" {
			out = append(out, rec)
		}
	}
	return dedupDeviceRecords(out), nil
}

// ParseArduinoBoardsTxt imports MCU metadata from an Arduino platform
// boards.txt file. Example:
//
//	uno.name=Arduino Uno
//	uno.build.mcu=atmega328p
//	uno.build.f_cpu=16000000L
//	uno.upload.maximum_size=32256
func ParseArduinoBoardsTxt(data []byte) []DeviceRecord {
	type boardInfo struct {
		id, name, mcu, board, fcpu, maxSize string
	}
	boards := map[string]*boardInfo{}
	order := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		dot := strings.IndexByte(key, '.')
		if dot <= 0 {
			continue
		}
		id, prop := key[:dot], key[dot+1:]
		b := boards[id]
		if b == nil {
			b = &boardInfo{id: id}
			boards[id] = b
			order = append(order, id)
		}
		switch prop {
		case "name":
			b.name = val
		case "build.mcu":
			b.mcu = val
		case "build.board":
			b.board = val
		case "build.f_cpu":
			b.fcpu = val
		case "upload.maximum_size":
			b.maxSize = val
		}
	}
	var out []DeviceRecord
	for _, id := range order {
		b := boards[id]
		mcu := strings.TrimSpace(b.mcu)
		if mcu == "" {
			continue
		}
		low := strings.ToLower(mcu)
		core := ""
		switch {
		case strings.HasPrefix(low, "atmega") || strings.HasPrefix(low, "attiny"):
			core = "8-bit AVR"
		case strings.HasPrefix(low, "samd") || strings.HasPrefix(low, "sam"):
			core = "ARM Cortex-M0+"
		case strings.HasPrefix(low, "nrf"):
			core = "ARM Cortex-M4F"
		case strings.HasPrefix(low, "stm32") || strings.HasPrefix(low, "rp2040"):
			core = "ARM Cortex-M"
		default:
			core = "Arduino MCU"
		}
		flashKB := 0
		if b.maxSize != "" {
			if n, err := strconv.Atoi(b.maxSize); err == nil && n > 0 {
				flashKB = (n + 1023) / 1024
			}
		}
		note := fmt.Sprintf("Arduino board %s", strings.TrimSpace(b.name))
		if strings.TrimSpace(b.board) != "" {
			note += " (" + strings.TrimSpace(b.board) + ")"
		}
		if strings.TrimSpace(b.fcpu) != "" {
			note += ", f_cpu=" + strings.TrimSpace(b.fcpu)
		}
		out = append(out, DeviceRecord{
			Name:    strings.ToUpper(mcu),
			Kind:    "mcu",
			Vendor:  "Arduino",
			Family:  strings.TrimSpace(b.name),
			Core:    core,
			FlashKB: flashKB,
			Status:  DeviceStatusSelectionOnly,
			Source:  "arduino-boards:" + id,
			Note:    note,
		})
	}
	return dedupDeviceRecords(out)
}

func normalizeCSVHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "\ufeff")
	return s
}

// ParseLCSCBOMCSV imports parts from a 立创EDA/LCSC BOM export (Chinese or
// English column headers). Accepted MPN headers: MPN, Manufacturer Part Number,
// 商品型号, 型号; manufacturer: Manufacturer, 制造商, 厂商; LCSC code: LCSC Part #,
// 立创商城编号, 商品编号; footprint: Footprint, 封装.
func ParseLCSCBOMCSV(data []byte) ([]DeviceRecord, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse LCSC BOM CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	header := rows[0]
	idx := map[string]int{}
	for i, h := range header {
		idx[normalizeCSVHeader(h)] = i
	}
	find := func(names ...string) int {
		for _, n := range names {
			if i, ok := idx[normalizeCSVHeader(n)]; ok {
				return i
			}
		}
		return -1
	}
	mpnCol := find("mpn", "manufacturer part number", "商品型号", "型号", "value")
	mfrCol := find("manufacturer", "制造商", "厂商", "品牌")
	lcscCol := find("lcsc part #", "lcsc part", "立创商城编号", "商品编号", "lcsc")
	fpCol := find("footprint", "封装")
	commentCol := find("comment", "注释", "名称")
	if mpnCol < 0 {
		return nil, fmt.Errorf("parse LCSC BOM CSV: no MPN/型号 column found")
	}
	cell := func(row []string, col int) string {
		if col < 0 || col >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[col])
	}
	var out []DeviceRecord
	for _, row := range rows[1:] {
		mpn := cell(row, mpnCol)
		if mpn == "" || strings.EqualFold(mpn, "mpn") {
			continue
		}
		lcsc := cell(row, lcscCol)
		note := "立创EDA/LCSC BOM 导入"
		if c := cell(row, commentCol); c != "" && c != mpn {
			note += " · " + c
		}
		out = append(out, DeviceRecord{
			Name:    mpn,
			Kind:    "part",
			Vendor:  cell(row, mfrCol),
			Package: cell(row, fpCol),
			Status:  DeviceStatusSelectionOnly,
			Source:  "lcsc-bom:" + lcsc,
			Note:    note,
		})
	}
	return dedupDeviceRecords(out), nil
}

func dedupDeviceRecords(in []DeviceRecord) []DeviceRecord {
	seen := map[string]bool{}
	out := make([]DeviceRecord, 0, len(in))
	for _, rec := range in {
		name := strings.TrimSpace(rec.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		rec.Name = name
		out = append(out, rec)
	}
	return out
}

func statusRank(s string) int {
	switch s {
	case DeviceStatusVerified:
		return 4
	case DeviceStatusPorted:
		return 3
	case DeviceStatusSelectionOnly:
		return 2
	case DeviceStatusUnsupported:
		return 1
	}
	return 0
}

// MergeDeviceDB merges imported records into base without ever downgrading an
// existing stronger record (verified > ported > selection_only > unsupported).
// New records are appended in deterministic name order.
func MergeDeviceDB(base DeviceDBFile, imported []DeviceRecord) DeviceDBFile {
	if base.SchemaVersion <= 0 {
		base.SchemaVersion = 1
	}
	byKey := map[string]int{}
	out := append([]DeviceRecord(nil), base.Entries...)
	for i, rec := range out {
		key := strings.ToLower(strings.TrimSpace(rec.Name))
		if key != "" {
			byKey[key] = i
		}
	}
	var extras []DeviceRecord
	seenNew := map[string]bool{}
	for _, rec := range imported {
		rec.Name = strings.TrimSpace(rec.Name)
		if rec.Name == "" {
			continue
		}
		key := strings.ToLower(rec.Name)
		if i, ok := byKey[key]; ok {
			if statusRank(rec.Status) > statusRank(out[i].Status) {
				out[i] = rec
			}
			continue
		}
		if seenNew[key] {
			continue
		}
		seenNew[key] = true
		extras = append(extras, rec)
	}
	sort.SliceStable(extras, func(i, j int) bool {
		return strings.ToLower(extras[i].Name) < strings.ToLower(extras[j].Name)
	})
	out = append(out, extras...)
	base.Entries = out
	return base
}

func ParseDeviceDBJSON(data []byte) (DeviceDBFile, error) {
	var db DeviceDBFile
	if err := json.Unmarshal(data, &db); err != nil {
		return db, fmt.Errorf("parse device db JSON: %w", err)
	}
	return db, nil
}

func MarshalDeviceDBJSON(db DeviceDBFile) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(db); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

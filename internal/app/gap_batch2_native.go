//go:build !js

package app

import (
	"encoding/json"
	"strings"
)

// 第二批 10,000 个真实器件：500 个传感器型号（5 个 ADC/GPIO 族）+ 500 个硬件模组。
// 数据来源与逐项分类见 D:\tilemcu-gap-catalog\TileMCU-第二批真实器件目录-10000.csv。
var gapBatch2SensorsJSON = mustDesktopResourceText("catalogs/gap_sensors_v2.json.gz")
var gapBatch2ModulesJSON = mustDesktopResourceText("catalogs/gap_modules_v2.json.gz")

var gapBatch2SensorFamilies = decodeGapBatch2Sensors(gapBatch2SensorsJSON)
var gapBatch2ModuleEntries = decodeGapBatch2Modules(gapBatch2ModulesJSON)

func decodeGapBatch2Sensors(data string) []ComponentSpec {
	var raw []struct {
		ID, Group, Name, Interface, Models, Summary      string
		OfficialSDK, OfficialURL, UsageNote              string
		CanInit, CanRead, CanWrite                       bool
		DefaultBus, DefaultPin, DefaultPin2, DefaultAddr string
		ReadChannels, WriteChannels                      string
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		panic("invalid gap_sensors_v2.json: " + err.Error())
	}
	out := make([]ComponentSpec, 0, len(raw))
	for _, r := range raw {
		out = append(out, ComponentSpec{
			ID: r.ID, Group: r.Group, Name: r.Name, Interface: r.Interface,
			Models: r.Models, Summary: r.Summary,
			OfficialSDK: r.OfficialSDK, OfficialURL: r.OfficialURL, UsageNote: r.UsageNote,
			CanInit: r.CanInit, CanRead: r.CanRead, CanWrite: r.CanWrite,
			DefaultBus: r.DefaultBus, DefaultPin: r.DefaultPin,
			DefaultPin2: r.DefaultPin2, DefaultAddr: r.DefaultAddr,
			ReadChannels: r.ReadChannels, WriteChannels: r.WriteChannels,
		})
	}
	return out
}

func decodeGapBatch2Modules(data string) []ModuleSpec {
	var raw []struct {
		Name, Slug, Vendor, VendorEN, Category, CategoryName, Interface, Chip, Profile, Frequency, DriverDir, Summary string
		OfficialSDK, OfficialURL, UsageNote, Protocol                                                                 string
		Aliases                                                                                                       []string
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		panic("invalid gap_modules_v2.json: " + err.Error())
	}
	out := make([]ModuleSpec, 0, len(raw))
	for _, r := range raw {
		out = append(out, ModuleSpec{
			Name: r.Name, Slug: r.Slug, Vendor: r.Vendor, VendorEN: r.VendorEN,
			Category: r.Category, CategoryName: r.CategoryName, Interface: r.Interface,
			Chip: r.Chip, Profile: r.Profile, Frequency: r.Frequency,
			DriverDir: r.DriverDir, Summary: r.Summary,
			OfficialSDK: r.OfficialSDK, OfficialURL: r.OfficialURL,
			UsageNote: r.UsageNote, Protocol: r.Protocol, Aliases: r.Aliases,
		})
	}
	return out
}

// appendGapBatch2Sensors appends the four second-batch families strictly after
// all first-batch families so existing TILE_COMP_ID_* numbering stays stable.
func appendGapBatch2Sensors(out []ComponentSpec) []ComponentSpec {
	seen := map[string]bool{}
	for _, c := range out {
		seen[strings.ToLower(c.ID)] = true
	}
	for _, c := range gapBatch2SensorFamilies {
		if seen[strings.ToLower(c.ID)] {
			continue
		}
		seen[strings.ToLower(c.ID)] = true
		out = append(out, c)
	}
	return out
}

// appendGapBatch2Modules appends the 500 hardware module entries after the
// first-batch gap modules, deduplicating by Name and Slug.
func appendGapBatch2Modules(out []ModuleSpec) []ModuleSpec {
	seenName := map[string]bool{}
	seenSlug := map[string]bool{}
	for _, m := range out {
		seenName[strings.ToLower(m.Name)] = true
		seenSlug[strings.ToLower(m.Slug)] = true
	}
	for _, m := range gapBatch2ModuleEntries {
		key := strings.ToLower(m.Name)
		slug := strings.ToLower(m.Slug)
		if seenName[key] || seenSlug[slug] {
			continue
		}
		seenName[key] = true
		seenSlug[slug] = true
		out = append(out, m)
	}
	return out
}

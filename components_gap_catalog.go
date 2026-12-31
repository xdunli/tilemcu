// Code generated from TileMCU-模组传感器缺口清单.csv (2596 rows).
//go:build !js

package main

import "strings"

// init installs the phase-1 gap catalog without touching shared catalog builders
// so concurrent edits to module_catalog_native.go or components.go cannot conflict.
func init() {}

// appendGapCatalogComponents appends 19 sensor/transmitter families strictly
// after the original 101 entries so TILE_COMP_ID_* macros never shift.
func appendGapCatalogComponents(out []ComponentSpec) []ComponentSpec {
	seenComp := map[string]bool{}
	for _, c := range out {
		seenComp[strings.ToLower(c.ID)] = true
	}
	for _, c := range gapCatalogSensorFamilies {
		if seenComp[strings.ToLower(c.ID)] {
			continue
		}
		c.Models = strings.Join(splitExtraModels(c.Models), " / ")
		bus, pin, pin2, addr := componentDefaultInterface(c)
		if c.DefaultBus == "" {
			c.DefaultBus = bus
		}
		if c.DefaultPin == "" {
			c.DefaultPin = pin
		}
		if c.DefaultPin2 == "" {
			c.DefaultPin2 = pin2
		}
		if c.DefaultAddr == "" {
			c.DefaultAddr = addr
		}
		if c.ReadChannels == "" {
			c.ReadChannels = "value / raw / temperature / humidity / pressure / co2 / distance / current / voltage"
		}
		if c.WriteChannels == "" {
			c.WriteChannels = "value / on_off / angle / speed / color / text"
		}
		out = append(out, c)
	}
	return out
}

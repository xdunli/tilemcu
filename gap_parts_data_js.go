//go:build js

package main

// Browser/wasm builds get the 10,000-row parts catalog via the lazy JSON chunk
// (assets/lazy/gap_parts.json requested by the web runtime), never embedded in
// the wasm binary. These stubs keep shared builders compiling for GOOS=js.
func appendGapPartsModules(out []ModuleSpec) []ModuleSpec { return out }

func appendGapPartsSensors(out []ComponentSpec) []ComponentSpec { return out }

var gapPartsModules []ModuleSpec
var gapPartsSensorFamilies []ComponentSpec

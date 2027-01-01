//go:build js

package main

// Browser builds receive the batch-2 sensor families and modules through
// core_catalog.json, which is regenerated from the native catalog snapshot.
func appendGapBatch2Sensors(out []ComponentSpec) []ComponentSpec { return out }
func appendGapBatch2Modules(out []ModuleSpec) []ModuleSpec       { return out }
package codegen

import "tilemcu/internal/protocol"

// Shared code generation result types. They live outside codegen.go so the
// browser main module can receive results from the lazy codegen WASM worker
// without compiling the generator itself.

// BlockSpan maps generated source lines back to the routine/block that produced
// them. Compile diagnostics use these spans to point back at Tile blocks.
type BlockSpan struct {
	File      string
	RoutineID string
	BlockID   string
	StartLine int
	EndLine   int
}

// GeneratedProject is the complete set of files produced from a Project.
type GeneratedProject struct {
	Files        []protocol.GeneratedFile
	Warnings     []string
	Routines     int
	Blocks       int
	Variables    []string
	UsedMods     []string
	Spans        []BlockSpan
	RealSDK      bool
	SDKID        string
	SDKName      string
	DeviceMacro  string
	FamilyDefine string
	HALHeader    string
}

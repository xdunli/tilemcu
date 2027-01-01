package main

// Protocol shared by the browser main module and the lazy codegen WASM worker.
// The worker owns block-to-C code generation, SDK pack assembly and the
// optional report/device-tree/migration exports; the main module sends a
// project snapshot and receives the generated files.

type codegenWorkerRequest struct {
	Mode    string         `json:"mode"` // preview | target
	Project *Project       `json:"project"`
	Options *ExportOptions `json:"options,omitempty"`
	Prefix  string         `json:"prefix,omitempty"`
}

type codegenWorkerResponse struct {
	Gen           *GeneratedProject `json:"gen,omitempty"`
	Capture       *ideWriterCapture `json:"capture,omitempty"`
	Extras        []ExportExtraFile `json:"extras,omitempty"`
	ExtraWarnings []string          `json:"extraWarnings,omitempty"`
	Error         string            `json:"error,omitempty"`
}
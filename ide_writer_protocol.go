package main

// IDE project writer protocol shared by the browser main module and the
// lazy-loaded ide_writer WASM worker. It contains plain JSON-serializable
// snapshots so the worker only needs a small subset of the project model.

type ideProjectSettingsSnapshot struct {
	TargetPlatform string   `json:"targetPlatform,omitempty"`
	Toolchain      string   `json:"toolchain,omitempty"`
	CStandard      string   `json:"cStandard,omitempty"`
	OptLevel       string   `json:"optLevel,omitempty"`
	FloatABI       string   `json:"floatAbi,omitempty"`
	Defines        []string `json:"defines,omitempty"`
	IncludePaths   []string `json:"includePaths,omitempty"`
}

type ideProjectSnapshot struct {
	Name                   string                     `json:"name"`
	Chip                   string                     `json:"chip"`
	BusinessCode           string                     `json:"businessCode,omitempty"`
	Settings               ideProjectSettingsSnapshot `json:"settings"`
	ResolvedIncludePaths   []string                   `json:"resolvedIncludePaths,omitempty"`
	HasLegacyStdPeriphTree bool                       `json:"hasLegacyStdPeriphTree,omitempty"`
	HasCompatHALHeader     bool                       `json:"hasCompatHALHeader,omitempty"`
}

type ideLayoutSnapshot struct {
	ProjectName string   `json:"projectName"`
	Device      string   `json:"device,omitempty"`
	Vendor      string   `json:"vendor,omitempty"`
	Core        string   `json:"core,omitempty"`
	CPUTag      string   `json:"cpuTag,omitempty"`
	FlashKB     int      `json:"flashKB,omitempty"`
	RAMKB       int      `json:"ramKB,omitempty"`
	Sources     []string `json:"sources,omitempty"`
	IsCortexM   bool     `json:"isCortexM,omitempty"`
	RealSDK     bool     `json:"realSDK,omitempty"`
	DeviceMacro string   `json:"deviceMacro,omitempty"`
	Toolchain   string   `json:"toolchain,omitempty"`
}

type ideChipSnapshot struct {
	Name    string `json:"name"`
	Core    string `json:"core,omitempty"`
	Vendor  string `json:"vendor,omitempty"`
	FlashKB int    `json:"flashKB,omitempty"`
	RAMKB   int    `json:"ramKB,omitempty"`
}

type ideWriterJob struct {
	Kind       string             `json:"kind"`
	Project    ideProjectSnapshot `json:"project"`
	Layout     ideLayoutSnapshot  `json:"layout"`
	StartupASM string             `json:"startupASM,omitempty"`
	LinkerSCT  string             `json:"linkerSCT,omitempty"`
	LinkerPath string             `json:"linkerPath,omitempty"`
	March      string             `json:"march,omitempty"`
	ABI        string             `json:"abi,omitempty"`
	Sources    []string           `json:"sources,omitempty"`
	Includes   []string           `json:"includes,omitempty"`
	Defines    []string           `json:"defines,omitempty"`
}

type ideWriterRequest struct {
	Target       string              `json:"target"`
	Jobs         []ideWriterJob      `json:"jobs,omitempty"`
	ExtraIDE     bool                `json:"extraIDE,omitempty"`
	ExtraProject *ideProjectSnapshot `json:"extraProject,omitempty"`
	ExtraLayout  *ideLayoutSnapshot  `json:"extraLayout,omitempty"`
	Chip         *ideChipSnapshot    `json:"chip,omitempty"`
	Files        []GeneratedFile     `json:"files,omitempty"`
	DeviceMacro  string              `json:"deviceMacro,omitempty"`
	FamilyDefine string              `json:"familyDefine,omitempty"`
}

type ideWriterResponse struct {
	Files        []GeneratedFile `json:"files,omitempty"`
	ReplaceFiles bool            `json:"replaceFiles,omitempty"`
	Error        string          `json:"error,omitempty"`
}

// ideWriterCapture collects the inputs that the native-only IDE project
// writers need while the codegen worker generates a project. The main browser
// module receives it in the codegen worker response and forwards it to the
// lazy ide_writer worker.
type ideWriterCapture struct {
	Jobs         []ideWriterJob      `json:"jobs,omitempty"`
	ExtraIDE     bool                `json:"extraIDE,omitempty"`
	ExtraProject *ideProjectSnapshot `json:"extraProject,omitempty"`
	ExtraLayout  *ideLayoutSnapshot  `json:"extraLayout,omitempty"`
}

package protocol

// IDE project writer protocol shared by the main module and the lazy-loaded
// ide_writer WASM worker. It contains plain JSON-serializable snapshots so
// the worker only needs a small subset of the project model.

type ProjectSettingsSnapshot struct {
	TargetPlatform string   `json:"targetPlatform,omitempty"`
	Toolchain      string   `json:"toolchain,omitempty"`
	CStandard      string   `json:"cStandard,omitempty"`
	OptLevel       string   `json:"optLevel,omitempty"`
	FloatABI       string   `json:"floatAbi,omitempty"`
	Defines        []string `json:"defines,omitempty"`
	IncludePaths   []string `json:"includePaths,omitempty"`
}

type ProjectSnapshot struct {
	Name                   string                  `json:"name"`
	Chip                   string                  `json:"chip"`
	BusinessCode           string                  `json:"businessCode,omitempty"`
	Settings               ProjectSettingsSnapshot `json:"settings"`
	ResolvedIncludePaths   []string                `json:"resolvedIncludePaths,omitempty"`
	HasLegacyStdPeriphTree bool                    `json:"hasLegacyStdPeriphTree,omitempty"`
	HasCompatHALHeader     bool                    `json:"hasCompatHALHeader,omitempty"`
}

type LayoutSnapshot struct {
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

type ChipSnapshot struct {
	Name    string `json:"name"`
	Core    string `json:"core,omitempty"`
	Vendor  string `json:"vendor,omitempty"`
	FlashKB int    `json:"flashKB,omitempty"`
	RAMKB   int    `json:"ramKB,omitempty"`
}

type WriterJob struct {
	Kind       string          `json:"kind"`
	Project    ProjectSnapshot `json:"project"`
	Layout     LayoutSnapshot  `json:"layout"`
	StartupASM string          `json:"startupASM,omitempty"`
	LinkerSCT  string          `json:"linkerSCT,omitempty"`
	LinkerPath string          `json:"linkerPath,omitempty"`
	March      string          `json:"march,omitempty"`
	ABI        string          `json:"abi,omitempty"`
	Sources    []string        `json:"sources,omitempty"`
	Includes   []string        `json:"includes,omitempty"`
	Defines    []string        `json:"defines,omitempty"`
}

type WriterRequest struct {
	Target       string           `json:"target"`
	Jobs         []WriterJob      `json:"jobs,omitempty"`
	ExtraIDE     bool             `json:"extraIDE,omitempty"`
	ExtraProject *ProjectSnapshot `json:"extraProject,omitempty"`
	ExtraLayout  *LayoutSnapshot  `json:"extraLayout,omitempty"`
	Chip         *ChipSnapshot    `json:"chip,omitempty"`
	Files        []GeneratedFile  `json:"files,omitempty"`
	DeviceMacro  string           `json:"deviceMacro,omitempty"`
	FamilyDefine string           `json:"familyDefine,omitempty"`
	// Precomputed in the codegen worker (which has the full Project model and
	// bsp_cmsis/bsp_stm32 templates) so the lightweight ide_writer worker does
	// not need to embed BSP templates or the full project/pruning model.
	ESP8266ComponentBSP string `json:"esp8266ComponentBsp,omitempty"`
	STM32ArduinoBSP     string `json:"stm32ArduinoBsp,omitempty"`
}

type WriterResponse struct {
	Files        []GeneratedFile `json:"files,omitempty"`
	ReplaceFiles bool            `json:"replaceFiles,omitempty"`
	Error        string          `json:"error,omitempty"`
}

// WriterCapture collects the inputs that the native-only IDE project writers
// need while the codegen worker generates a project. The main browser module
// receives it in the codegen worker response and forwards it to the lazy
// ide_writer worker.
type WriterCapture struct {
	Jobs         []WriterJob      `json:"jobs,omitempty"`
	ExtraIDE     bool             `json:"extraIDE,omitempty"`
	ExtraProject *ProjectSnapshot `json:"extraProject,omitempty"`
	ExtraLayout  *LayoutSnapshot  `json:"extraLayout,omitempty"`
	// Precomputed Arduino-specific BSP payloads (see WriterRequest).
	ESP8266ComponentBSP string `json:"esp8266ComponentBsp,omitempty"`
	STM32ArduinoBSP     string `json:"stm32ArduinoBsp,omitempty"`
}

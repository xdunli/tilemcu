//go:build js

package main

import "errors"

// The browser build cannot launch local compilers or flashing CLIs. Only the
// small data types and stubs used by shared UI code live here; the real
// implementations are excluded with //go:build !js to keep tilemcu.wasm small.

type CompilerInfo struct {
	Key        string
	Label      string
	Path       string
	Family     string
	IncludeDir string
	BinDir     string
	UV4        string
}

type CompileDiagnostic struct {
	Severity    string
	File        string
	Line        int
	Column      int
	Message     string
	RoutineID   string
	BlockID     string
	RoutineName string
	BlockLabel  string
	Mapped      bool
}

type FirmwareArtifact struct {
	Name  string
	Path  string
	Kind  string
	Bytes int64
}

type CompileResult struct {
	OK           bool
	Toolchain    string
	Compiler     string
	Command      string
	Output       string
	Diagnostics  []CompileDiagnostic
	Errors       int
	Warnings     int
	DurationMS   int64
	Message      string
	TargetChip   string
	ProjectTool  string
	CheckedFiles int
	OutputDir    string
	Skipped      []string
	Firmware     []FirmwareArtifact
	Size         *FirmwareSizeReport // Flash/RAM usage parsed from the built ELF
}

func fileExists(path string) bool { return false }

type FlashTool struct {
	ID   string
	Name string
	Path string
}

type FlashRequest struct {
	Artifact FirmwareArtifact
	Chip     string
	ToolID   string
	Port     string
	Baud     string
}

type FlashResult struct {
	OK      bool
	ToolID  string
	Tool    string
	Command string
	Output  string
	Message string
}

func CompileProject(p *Project, preferred string) *CompileResult {
	chip := ""
	if p != nil {
		chip = p.Chip
	}
	return &CompileResult{
		Message:    "当前环境不支持直接调用本地编译工具链。请使用「导出」下载完整工程压缩包，解压后在 Keil MDK / Keil C51 或 CMake 工具链中编译。",
		TargetChip: chip,
		Skipped:    []string{"browser"},
	}
}

func DetectCompilers() []*CompilerInfo {
	return nil
}

func DetectFlashTools() []FlashTool {
	return nil
}

func BuildFlashArgs(tool FlashTool, art FirmwareArtifact, chipName, port, baud string) ([]string, error) {
	return nil, errors.New("网页版不支持直接烧录，请导出工程后在本地编译并烧录")
}

func FlashFirmware(req FlashRequest) FlashResult {
	return FlashResult{
		ToolID:  req.ToolID,
		Message: "网页版不支持直接烧录，请导出工程后在本地编译并烧录",
	}
}

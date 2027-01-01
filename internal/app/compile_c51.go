//go:build !js

package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// compileC51Project builds an 8051/C51 project in a temporary sandbox.
// Imported Keil projects are built with the installed uVision batch builder so
// their own .uvproj/.uvprojx settings, startup file and scatter/memory layout
// are honoured. TileMCU-generated 8051 projects are compiled directly with
// C51.EXE, linked with BL51.EXE and converted to Intel HEX with OH51.EXE.
func compileC51Project(proj, orig *Project, c51 *CompilerInfo) *CompileResult {
	start := time.Now()
	res := &CompileResult{
		TargetChip:  proj.Chip,
		ProjectTool: proj.Settings.Toolchain,
		Toolchain:   "c51",
		Compiler:    c51.Path,
	}
	tmpRoot, err := os.MkdirTemp("", "tilemcu-c51-*")
	if err != nil {
		res.Message = "创建临时构建目录失败：" + err.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	defer os.RemoveAll(tmpRoot)

	buildProj := proj.DeepCopy()
	buildProj.EnsureSettings()
	if _, err := ExportProject(buildProj, tmpRoot); err != nil {
		res.Message = "准备临时 C51 工程失败：" + err.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	res.CheckedFiles = countCSources(tmpRoot)

	// Imported Keil C51/C251 projects keep their original project files.
	// Build a copy of that project in the temp sandbox via UV4.
	if buildProj.PreserveSourceTree {
		if uvProj := findC51ProjectFile(tmpRoot); uvProj != "" && c51.UV4 != "" {
			return buildC51WithUV4(res, c51, tmpRoot, uvProj, start, buildProj.Name)
		}
	}
	return buildC51WithCLI(res, c51, tmpRoot, start, buildProj.Name)
}

func findC51ProjectFile(root string) string {
	var uvprojx, uvproj string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if err == nil && d.IsDir() && strings.EqualFold(d.Name(), "TileMCU") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".uvprojx" && uvprojx == "" {
			uvprojx = path
		} else if ext == ".uvproj" && uvproj == "" {
			uvproj = path
		}
		return nil
	})
	if uvprojx != "" {
		return uvprojx
	}
	return uvproj
}

var reKeilSummary = regexp.MustCompile(`(?i)(\d+)\s+Error\(s\),\s*(\d+)\s+Warning\(s\)`)
var reC51Summary = regexp.MustCompile(`(?i)(\d+)\s+Warning\(s\),\s*(\d+)\s+Error\(s\)`)

func parseC51SummaryCounts(text string) (errorsN, warningsN int, found bool) {
	if m := reKeilSummary.FindStringSubmatch(text); len(m) == 3 {
		errorsN, _ = strconv.Atoi(m[1])
		warningsN, _ = strconv.Atoi(m[2])
		return errorsN, warningsN, true
	}
	if m := reC51Summary.FindStringSubmatch(text); len(m) == 3 {
		warningsN, _ = strconv.Atoi(m[1])
		errorsN, _ = strconv.Atoi(m[2])
		return errorsN, warningsN, true
	}
	return 0, 0, false
}

var reC51Diag = regexp.MustCompile(`(?i)^\*\*\*\s+(ERROR|WARNING)\s+(C\d+)\s+IN LINE\s+(\d+)\s+OF\s+([^:]+):\s*(.*)$`)

func parseC51Diagnostics(output string) []CompileDiagnostic {
	out := []CompileDiagnostic{}
	for _, raw := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if m := reC51Diag.FindStringSubmatch(line); len(m) == 6 {
			ln, _ := strconv.Atoi(m[3])
			sev := strings.ToLower(m[1])
			out = append(out, CompileDiagnostic{Severity: sev, File: m[4], Line: ln, Message: m[5]})
		}
	}
	return out
}

func buildC51WithUV4(res *CompileResult, c51 *CompilerInfo, tmpRoot, uvProj string, start time.Time, projectName string) *CompileResult {
	projDir := filepath.Dir(uvProj)
	logPath := filepath.Join(tmpRoot, "uv4-build.log")
	args := []string{"-b", filepath.Base(uvProj), "-o", logPath}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c51.UV4, args...)
	cmd.Dir = projDir
	cmdOut, cmdErr := cmd.CombinedOutput()
	logText := ""
	if b, err := os.ReadFile(logPath); err == nil {
		logText = string(b)
	}
	if strings.TrimSpace(logText) == "" {
		logText = string(cmdOut)
	}
	// UV4 writes diagnostics in Chinese/English locales; derive counts from
	// the final summary when available.
	errorsN, warningsN := 0, 0
	if e, w, ok := parseC51SummaryCounts(logText); ok {
		errorsN, warningsN = e, w
	} else if cmdErr != nil {
		errorsN = 1
	}
	res.Errors = errorsN
	res.Warnings = warningsN
	res.Diagnostics = parseC51Diagnostics(logText)
	res.Output = sanitizeCompileOutput(strings.TrimSpace(logText), projDir, tmpRoot)
	res.Command = fmt.Sprintf("%s -b %s", c51.UV4, filepath.Base(uvProj))
	res.DurationMS = time.Since(start).Milliseconds()

	artifacts := collectC51Artifacts(projDir, tmpRoot)
	if errorsN == 0 && len(artifacts) > 0 {
		fwDir := firmwareOutputDir(&Project{Name: projectName})
		if len(fwDir) > 0 {
			if final, err := copyArtifactsToFirmwareDir(artifacts, fwDir); err == nil {
				artifacts = final
			}
		}
		res.OK = true
		res.Firmware = artifacts
		res.OutputDir = filepath.Dir(artifacts[0].Path)
		res.Message = fmt.Sprintf("Keil C51 编译成功：%d 个文件，%d 条警告，生成 %d 个固件文件", res.CheckedFiles, warningsN, len(artifacts))
		return res
	}
	if cmdErr != nil && res.Errors == 0 {
		res.Errors = 1
	}
	res.Message = fmt.Sprintf("Keil C51 编译失败：%d 个错误，%d 条警告", res.Errors, res.Warnings)
	if res.Errors == 0 {
		res.Message = "Keil C51 编译完成，但未生成可烧录固件文件"
	}
	return res
}

func collectC51Artifacts(root, tmpRoot string) []FirmwareArtifact {
	found := map[string]string{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".hex" || ext == ".bin" || ext == ".omf" {
			if ext == ".bin" && found[".hex"] != "" {
				return nil
			}
			if found[ext] == "" || ext == ".hex" {
				found[ext] = path
			}
		}
		return nil
	})
	order := []string{".hex", ".bin", ".omf"}
	out := []FirmwareArtifact{}
	for _, ext := range order {
		p := found[ext]
		if p == "" {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || st.IsDir() || st.Size() == 0 {
			continue
		}
		kind := strings.TrimPrefix(ext, ".")
		name := "firmware" + ext
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		artDir := filepath.Join(tmpRoot, "_firmware_artifacts")
		_ = os.MkdirAll(artDir, 0o755)
		outPath := filepath.Join(artDir, name)
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			continue
		}
		out = append(out, FirmwareArtifact{Name: name, Path: outPath, Kind: kind, Bytes: int64(len(data))})
	}
	return out
}

func buildC51WithCLI(res *CompileResult, c51 *CompilerInfo, tmpRoot string, start time.Time, projectName string) *CompileResult {
	srcDir := filepath.Join(tmpRoot, "Core", "Src")
	incDir := filepath.Join(tmpRoot, "Core", "Inc")
	if st, err := os.Stat(srcDir); err != nil || !st.IsDir() {
		// Imported exports keep generated sources under TileMCU/.
		srcDir = filepath.Join(tmpRoot, "TileMCU", "Core", "Src")
		incDir = filepath.Join(tmpRoot, "TileMCU", "Core", "Inc")
	}
	if st, err := os.Stat(srcDir); err != nil || !st.IsDir() {
		res.Errors = 1
		res.Message = "C51 编译失败：未找到生成的 Core/Src 源文件"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	srcs := []string{}
	entries, _ := os.ReadDir(srcDir)
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".c") {
			srcs = append(srcs, e.Name())
		}
	}
	sort.Strings(srcs)
	if len(srcs) == 0 {
		res.Errors = 1
		res.Message = "C51 编译失败：没有可编译的 C 源文件"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	objDir := filepath.Join(tmpRoot, "_c51_obj")
	if err := os.MkdirAll(objDir, 0o755); err != nil {
		res.Errors = 1
		res.Message = "C51 编译失败：" + err.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	incDirs := []string{}
	if c51.IncludeDir != "" {
		incDirs = append(incDirs, c51.IncludeDir)
		// Vendor-specific device headers (STC89C5xRC.H, STC8H.H, ...) live in
		// subdirectories such as C51/INC/STC.
		if st, err := os.Stat(filepath.Join(c51.IncludeDir, "STC")); err == nil && st.IsDir() {
			incDirs = append(incDirs, filepath.Join(c51.IncludeDir, "STC"))
		}
	}
	if st, err := os.Stat(incDir); err == nil && st.IsDir() {
		// Keil C51 rejects repeated INCDIR controls; multiple search paths
		// must be passed as one semicolon-separated list.
		incDirs = append(incDirs, incDir)
	}
	incArgs := []string{}
	if len(incDirs) > 0 {
		incArgs = append(incArgs, "INCDIR("+strings.Join(incDirs, ";")+")")
	}
	allOut := []string{}
	objs := []string{}
	variant := ""
	errorsN, warningsN := 0, 0
	for _, name := range srcs {
		src := filepath.Join(srcDir, name)
		args := append([]string{src, "LARGE"}, incArgs...)
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		cmd := exec.CommandContext(ctx, c51.Path, args...)
		cmd.Dir = srcDir
		out, err := cmd.CombinedOutput()
		cancel()
		text := string(out)
		allOut = append(allOut, text)
		matched := false
		if e, w, ok := parseC51SummaryCounts(text); ok {
			errorsN += e
			warningsN += w
			matched = true
		} else if err != nil {
			errorsN++
		}
		res.Diagnostics = append(res.Diagnostics, parseC51Diagnostics(text)...)
		obj := filepath.Join(srcDir, strings.TrimSuffix(name, filepath.Ext(name))+".obj")
		if err != nil && (!matched || !fileExists(obj)) {
			if matched {
				errorsN++
			}
			continue
		}
		if fileExists(obj) {
			objs = append(objs, obj)
		}
	}
	res.Errors = errorsN
	res.Warnings = warningsN
	res.Output = sanitizeCompileOutput(strings.TrimSpace(strings.Join(allOut, "\n")), tmpRoot, tmpRoot)
	res.Command = c51.Path + " " + strings.Join(srcs, " ")
	if errorsN > 0 || len(objs) == 0 {
		res.DurationMS = time.Since(start).Milliseconds()
		res.Message = fmt.Sprintf("Keil C51 编译失败：%d 个错误，%d 条警告", res.Errors, res.Warnings)
		return res
	}
	// Link with BL51. Output basename lives in objDir.
	linker := filepath.Join(c51.BinDir, "BL51.exe")
	hexer := filepath.Join(c51.BinDir, "OH51.exe")
	outBase := "firmware"
	linkArgs := []string{strings.Join(objs, ","), "TO", filepath.Join(objDir, outBase)}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	linkCmd := exec.CommandContext(ctx, linker, linkArgs...)
	linkCmd.Dir = objDir
	linkOut, linkErr := linkCmd.CombinedOutput()
	cancel()
	linkText := string(linkOut)
	allOut = append(allOut, linkText)
	res.Output = sanitizeCompileOutput(strings.TrimSpace(strings.Join(allOut, "\n")), tmpRoot, tmpRoot)
	linkOK := linkErr == nil || (strings.Contains(linkText, "0 ERROR(S)") && fileExists(filepath.Join(objDir, outBase)))
	if !linkOK {
		res.Errors = 1
		res.Message = "Keil C51 链接失败：" + strings.TrimSpace(linkText)
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Second)
	hexCmd := exec.CommandContext(ctx2, hexer, filepath.Join(objDir, outBase))
	hexCmd.Dir = objDir
	hexOut, hexErr := hexCmd.CombinedOutput()
	cancel2()
	allOut = append(allOut, string(hexOut))
	res.Output = sanitizeCompileOutput(strings.TrimSpace(strings.Join(allOut, "\n")), tmpRoot, tmpRoot)
	if hexErr != nil {
		res.Errors = 1
		res.Message = "Keil C51 生成 HEX 失败：" + strings.TrimSpace(string(hexOut))
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	variant = filepath.Join(objDir, outBase+".hex")
	if !fileExists(variant) {
		res.Errors = 1
		res.Message = "Keil C51 完成编译，但未生成 HEX 文件"
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	data, err := os.ReadFile(variant)
	if err != nil {
		res.Errors = 1
		res.Message = "读取 C51 固件失败：" + err.Error()
		res.DurationMS = time.Since(start).Milliseconds()
		return res
	}
	artDir := filepath.Join(tmpRoot, "_firmware_artifacts")
	_ = os.MkdirAll(artDir, 0o755)
	hexPath := filepath.Join(artDir, "firmware.hex")
	_ = os.WriteFile(hexPath, data, 0o644)
	artifacts := []FirmwareArtifact{{Name: "firmware.hex", Path: hexPath, Kind: "hex", Bytes: int64(len(data))}}
	fwDir := firmwareOutputDir(&Project{Name: projectName})
	if final, err := copyArtifactsToFirmwareDir(artifacts, fwDir); err == nil {
		artifacts = final
	}
	res.OK = true
	res.Firmware = artifacts
	res.OutputDir = filepath.Dir(artifacts[0].Path)
	res.DurationMS = time.Since(start).Milliseconds()
	res.Message = fmt.Sprintf("Keil C51 编译成功：%d 个文件，%d 条警告，生成 HEX 固件", res.CheckedFiles, warningsN)
	return res
}

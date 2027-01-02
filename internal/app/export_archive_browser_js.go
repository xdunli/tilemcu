//go:build js && !codegen_worker

package app

import (
	"fmt"
	"strings"
)

func mergeGeneratedFiles(base, extra []GeneratedFile) []GeneratedFile {
	out := append([]GeneratedFile{}, base...)
	index := make(map[string]int, len(out))
	for i := range out {
		index[strings.ReplaceAll(out[i].Path, "\\", "/")] = i
	}
	for _, f := range extra {
		key := strings.ReplaceAll(f.Path, "\\", "/")
		if i, ok := index[key]; ok {
			out[i] = f
			continue
		}
		index[key] = len(out)
		out = append(out, f)
	}
	return out
}

// buildExportArchiveRuntime generates the selected target in the lazy codegen
// worker. The worker also collects IDE writer inputs (capture) and generates
// optional report/device-tree/migration extras; the main module then delegates
// IDE project files to the existing ide_writer worker and packs the ZIP.
func buildExportArchiveRuntime(p *Project, includeProjectDoc bool, suffix string, opts ExportOptions) (*ExportArchive, error) {
	work, target, err := prepareExportArchiveProject(p)
	if err != nil {
		return nil, err
	}
	prefix := ""
	if projectedImported(work) {
		prefix = "TileMCU/"
	}
	resp, err := runBrowserCodegenWorker(codegenWorkerRequest{
		Mode:    "target",
		Project: work,
		Options: &opts,
		Prefix:  prefix,
	})
	if err != nil {
		return nil, fmt.Errorf("生成工程文件失败：%w", err)
	}
	gen := resp.Gen
	if gen == nil {
		return nil, fmt.Errorf("代码生成模块没有返回工程文件")
	}
	capture := resp.Capture
	if capture != nil && (len(capture.Jobs) > 0 || capture.ExtraIDE) {
		req := ideWriterRequest{
			Target:              target,
			Jobs:                capture.Jobs,
			ExtraIDE:            capture.ExtraIDE,
			ExtraProject:        capture.ExtraProject,
			ExtraLayout:         capture.ExtraLayout,
			Chip:                snapshotIDEChip(work),
			Files:               gen.Files,
			DeviceMacro:         gen.DeviceMacro,
			FamilyDefine:        gen.FamilyDefine,
			ESP8266ComponentBSP: capture.ESP8266ComponentBSP,
			STM32ArduinoBSP:     capture.STM32ArduinoBSP,
		}
		resp, werr := runBrowserIDEWriterWorker(req)
		if werr != nil {
			return nil, fmt.Errorf("生成 IDE 工程文件失败：%w", werr)
		}
		if resp.ReplaceFiles {
			gen.Files = resp.Files
		} else if len(resp.Files) > 0 {
			gen.Files = mergeGeneratedFiles(gen.Files, resp.Files)
		}
	}
	attachEmbeddedProjectMeta(work, gen)
	return packExportArchiveWithExtras(work, gen, target, includeProjectDoc, suffix, prefix, resp.Extras, resp.ExtraWarnings)
}

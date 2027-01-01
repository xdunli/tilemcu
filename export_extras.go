//go:build !js || codegen_worker

package main

import (
	"sort"
	"strings"
)

func buildExportExtras(p *Project, opts ExportOptions, prefix string) ([]ExportExtraFile, []string) {
	if p == nil {
		return nil, nil
	}
	var files []ExportExtraFile
	var warnings []string
	cleanPrefix := prefix
	if cleanPrefix != "" && !strings.HasSuffix(cleanPrefix, "/") {
		cleanPrefix += "/"
	}
	if opts.PinClockTXT {
		files = append(files, ExportExtraFile{
			Path: cleanPrefix + "reports/pin-clock-report.txt",
			Data: []byte(FormatPinClockReportTXT(p)),
		})
	}
	if opts.PinClockPDF {
		if pdf, err := BuildPinClockReportPDF(p); err == nil {
			files = append(files, ExportExtraFile{
				Path: cleanPrefix + "reports/pin-clock-report.pdf",
				Data: pdf,
			})
		} else {
			warnings = append(warnings, "PDF 报告生成失败："+err.Error())
		}
	}
	if opts.DeviceTree {
		dtFiles, dtWarn := buildDeviceTreeSnippets(p, cleanPrefix)
		files = append(files, dtFiles...)
		warnings = append(warnings, dtWarn...)
	}
	if opts.WasmSim {
		wasmFiles, wasmWarn := buildWASMExportFiles(p, cleanPrefix)
		files = append(files, wasmFiles...)
		warnings = append(warnings, wasmWarn...)
	}
	if opts.RTThread {
		rtFiles, rtWarn := buildRTThreadExportFiles(p, cleanPrefix)
		files = append(files, rtFiles...)
		warnings = append(warnings, rtWarn...)
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, warnings
}

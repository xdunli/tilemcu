//go:build !js || import_worker

package app

import (
	"errors"
	"path"
	"strings"
)

// ImportEDAProjectFromFiles 按文件后缀自动识别 EDA 工程并生成 TileMCU 初始化积木。
// 目前支持：嘉立创EDA专业版 .eprj3、嘉立创EDA标准版 JSON 原理图、KiCad 6+ .kicad_sch。
func ImportEDAProjectFromFiles(displayName string, files []ImportInput) (*Project, *ImportReport, error) {
	kind := detectEDAProjectKind(files)
	switch kind {
	case "kicad":
		return ImportKiCadProjectFromFiles(displayName, files)
	case "jlc":
		return ImportJLCEDAProjectFromFiles(displayName, files)
	default:
		return nil, nil, errors.New("未识别到支持的 EDA 工程：目前支持嘉立创EDA专业版 .eprj3 / 标准版 JSON 原理图，以及 KiCad 6/7/8/9 的 .kicad_sch 工程文件夹（旧版 .eprj/.eprj2/.sch 会提示转换）")
	}
}

func detectEDAProjectKind(files []ImportInput) string {
	hasKiCad, hasLegacyKiCadSch := false, false
	hasJLC := false
	hasStdJSON := false
	for _, f := range files {
		ext := strings.ToLower(path.Ext(strings.ReplaceAll(f.Path, "\\", "/")))
		switch ext {
		case ".kicad_sch":
			hasKiCad = true
		case ".kicad_pro", ".kicad_pcb":
			hasKiCad = true
		case ".sch":
			hasLegacyKiCadSch = true
		case ".eprj3", ".eprj2", ".eprj", ".esch2", ".epcb2":
			hasJLC = true
		case ".json":
			if easyedaStdLooksLikeJSON(f.Data) {
				hasStdJSON = true
			}
		}
	}
	if hasKiCad {
		return "kicad"
	}
	if hasLegacyKiCadSch && !hasJLC {
		return "kicad"
	}
	if hasJLC || hasStdJSON {
		return "jlc"
	}
	return ""
}

// extractEDAFromFiles 解析工程并返回统一中间模型（用于迁移分析、测试与生成器）。
func extractEDAFromFiles(displayName string, files []ImportInput) (*JLCEDAProject, error) {
	switch detectEDAProjectKind(files) {
	case "kicad":
		return extractKiCadFromFiles(displayName, files)
	case "jlc":
		return extractJLCEDAFromFiles(displayName, files)
	default:
		return nil, errors.New("未识别到支持的 EDA 工程：目前支持嘉立创EDA专业版 .eprj3 / 标准版 JSON 原理图，以及 KiCad 6/7/8/9 的 .kicad_sch 工程文件夹（旧版 .eprj/.eprj2/.sch 会提示转换）")
	}
}

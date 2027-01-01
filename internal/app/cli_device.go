//go:build !js

package app

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func cliRunDeviceCoverage(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("device-coverage", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outDir := fs.String("out", "docs", "coverage dashboard output directory")
	jsonOut := fs.Bool("json", false, "print JSON summary to stdout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	summary, err := WriteDeviceCoverageReport(*outDir)
	if err != nil {
		fmt.Fprintf(stderr, "生成覆盖率看板失败：%v\n", err)
		return 1
	}
	if *jsonOut {
		raw, _ := json.MarshalIndent(summary, "", "  ")
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fmt.Fprintf(stdout, "器件覆盖率看板已生成：%s\n", filepath.Join(*outDir, "device-coverage.html"))
	fmt.Fprintf(stdout, "  JSON：%s\n", filepath.Join(*outDir, "device-coverage.json"))
	fmt.Fprintf(stdout, "  目录型号：%d（curated %d，厂商 %d）\n", summary.CatalogModels, summary.CuratedModels, summary.VendorCount)
	fmt.Fprintf(stdout, "  状态：verified=%d ported=%d selection_only=%d unsupported=%d\n",
		summary.StatusCounts[DeviceStatusVerified], summary.StatusCounts[DeviceStatusPorted],
		summary.StatusCounts[DeviceStatusSelectionOnly], summary.StatusCounts[DeviceStatusUnsupported])
	return 0
}

func cliRunDeviceImport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("device-import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kind := fs.String("type", "", "import format: cmsis-pdsc | arduino-boards | lcsc-csv")
	file := fs.String("file", "", "input file")
	outPath := fs.String("out", "", "merge into this device_db.json (e.g. assets/device_db.json)")
	defaultVendor := fs.String("vendor", "", "vendor override for formats without vendor (arduino/lcsc)")
	jsonOut := fs.Bool("json", false, "print imported records JSON to stdout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*file) == "" {
		fmt.Fprintln(stderr, "用法：tilemcu device-import -type cmsis-pdsc|arduino-boards|lcsc-csv -file <path> [-out assets/device_db.json]")
		return 2
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintf(stderr, "读取导入文件失败：%v\n", err)
		return 1
	}
	var records []DeviceRecord
	switch strings.ToLower(strings.TrimSpace(*kind)) {
	case "cmsis", "cmsis-pdsc", "pdsc":
		records, err = ParseCMSISPackPDSC(data)
	case "arduino", "arduino-boards", "boards":
		records = ParseArduinoBoardsTxt(data)
	case "lcsc", "lcsc-csv", "csv":
		records, err = ParseLCSCBOMCSV(data)
	default:
		fmt.Fprintln(stderr, "不支持的导入格式，请使用 cmsis-pdsc / arduino-boards / lcsc-csv")
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "解析导入文件失败：%v\n", err)
		return 1
	}
	for i := range records {
		if records[i].Vendor == "" && strings.TrimSpace(*defaultVendor) != "" {
			records[i].Vendor = strings.TrimSpace(*defaultVendor)
		}
		if records[i].Source == "" {
			records[i].Source = "import:" + *file
		}
	}
	if strings.TrimSpace(*outPath) == "" {
		if *jsonOut {
			raw, _ := json.MarshalIndent(records, "", "  ")
			fmt.Fprintln(stdout, string(raw))
			return 0
		}
		fmt.Fprintf(stdout, "解析到 %d 条记录；未指定 -out，仅预览前 20 条：\n", len(records))
		for i, rec := range records {
			if i >= 20 {
				break
			}
			fmt.Fprintf(stdout, "  %s\t%s\t%s\t%s\n", rec.Name, rec.Vendor, rec.Core, rec.Status)
		}
		if len(records) > 20 {
			fmt.Fprintf(stdout, "  ... 其余 %d 条请用 -json 或 -out 查看\n", len(records)-20)
		}
		return 0
	}
	var base DeviceDBFile
	if existing, readErr := os.ReadFile(*outPath); readErr == nil {
		base, err = ParseDeviceDBJSON(existing)
		if err != nil {
			fmt.Fprintf(stderr, "读取现有器件数据库失败：%v\n", err)
			return 1
		}
	} else {
		base = DeviceDBFile{SchemaVersion: 1, Description: "TileMCU versioned external device database"}
	}
	merged := MergeDeviceDB(base, records)
	if problems := ValidateDeviceDB(merged); len(problems) > 0 {
		fmt.Fprintf(stderr, "合并后的器件数据库校验失败：%s\n", strings.Join(problems, "; "))
		return 1
	}
	merged.Updated = time.Now().Format("2006-01-02")
	raw, err := MarshalDeviceDBJSON(merged)
	if err != nil {
		fmt.Fprintf(stderr, "序列化器件数据库失败：%v\n", err)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil && filepath.Dir(*outPath) != "." {
		fmt.Fprintf(stderr, "创建输出目录失败：%v\n", err)
		return 1
	}
	if err := os.WriteFile(*outPath, raw, 0o644); err != nil {
		fmt.Fprintf(stderr, "写入器件数据库失败：%v\n", err)
		return 1
	}
	if *jsonOut {
		raw, _ := json.MarshalIndent(merged, "", "  ")
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fmt.Fprintf(stdout, "导入 %d 条记录，合并后共 %d 条，已写入 %s\n", len(records), len(merged.Entries), *outPath)
	return 0
}

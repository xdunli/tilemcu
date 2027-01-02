package app

import (
	"errors"
	"fmt"
	"strings"
)

// GapPartCodegenDecision is the code-generation gate result for one v3 part.
//
// gap_parts_v3 rows are real catalog entries with honest triage status:
//   - no_sdk_required: a passive/discrete/hardware-peripheral part; it is only
//     a BOM/selection item and never emits MCU driver code.
//   - blocked_unported: a programmable-interface chip whose real driver has not
//     been ported; code generation must refuse to emit any guessed driver.
//   - runtime_supported: an on-disk "verified" row that reuses an existing
//     TileMCU driver/chip support; no new guessed driver is emitted here.
//
// EmitDriver stays false for every v3 row: this gate only records selection/
// reuse boundaries and never guesses a new driver.
type GapPartCodegenDecision struct {
	Name          string
	Domain        string
	Category      string
	Subcategory   string
	DriverStatus  string
	NeedsSDK      bool
	EmitDriver    bool
	CodegenMode   string
	Reason        string
	UsageBoundary string
}

// DecideGapPartsV3Codegen turns one part row into an explicit codegen decision.
// It fails when the triage fields are internally inconsistent.
func DecideGapPartsV3Codegen(p PartSpec) (GapPartCodegenDecision, error) {
	d := GapPartCodegenDecision{
		Name:         p.Name,
		Domain:       p.Domain,
		Category:     p.Category,
		Subcategory:  p.Subcategory,
		DriverStatus: p.DriverStatus,
		NeedsSDK:     p.NeedsSDK,
		EmitDriver:   false,
	}
	switch p.DriverStatus {
	case "no_sdk_required":
		if p.NeedsSDK {
			return d, fmt.Errorf("gap_parts_v3 %s: no_sdk_required 与 needsSdk=true 矛盾", p.Name)
		}
		d.CodegenMode = "no_sdk_required"
		d.UsageBoundary = "仅进入 BOM/参数与选型；无 MCU 寄存器驱动，不生成任何初始化/读写代码"
		return d, nil
	case "blocked_unported":
		if !p.NeedsSDK {
			return d, fmt.Errorf("gap_parts_v3 %s: blocked_unported 要求 needsSdk=true", p.Name)
		}
		if strings.TrimSpace(p.BlockedReason) == "" {
			return d, fmt.Errorf("gap_parts_v3 %s: blocked_unported 缺少 blockedReason", p.Name)
		}
		d.CodegenMode = "blocked_unported"
		d.Reason = p.BlockedReason
		d.UsageBoundary = "未移植：禁止生成猜测性驱动/初始化/读写代码；需先完成原厂数据手册寄存器/时序核对与实板验证"
		return d, nil
	case "runtime_supported":
		if p.NeedsSDK {
			return d, fmt.Errorf("gap_parts_v3 %s: runtime_supported 要求 needsSdk=false", p.Name)
		}
		d.CodegenMode = "runtime_supported"
		d.UsageBoundary = "已核验：复用现有 TileMCU 组件/模组驱动或芯片支持，不生成猜测性新驱动"
		return d, nil
	default:
		return d, fmt.Errorf("gap_parts_v3 %s: 未知 driverStatus %q", p.Name, p.DriverStatus)
	}
}

// GapPartsV3CodegenAnnotation returns a single C comment line that a generated
// project may embed for a v3 part. It deliberately carries no driver code.
func GapPartsV3CodegenAnnotation(p PartSpec, d GapPartCodegenDecision) string {
	clean := func(s string) string {
		s = strings.ReplaceAll(s, "*/", "* /")
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return s
	}
	ident := fmt.Sprintf("%s | %s/%s/%s | status=%s", p.Name, p.Domain, p.Category, p.Subcategory, p.DriverStatus)
	if d.CodegenMode == "blocked_unported" {
		return "/* gap_parts_v3: " + clean(ident) + " | 不生成驱动：未移植，缺原厂寄存器/SDK/时序核对 */"
	}
	return "/* gap_parts_v3: " + clean(ident) + " | 仅 BOM/参数选型，无 MCU 寄存器驱动，不生成驱动代码 */"
}

// RecordGapPartsV3InProject attaches the chosen v3 parts to a generated
// project as non-driver annotations in the file-scope business-code area and
// returns their codegen decisions. For every v3 part EmitDriver stays false:
// blocked rows are refused with their per-model reason, no_sdk rows only
// contribute the BOM/selection comment.
func RecordGapPartsV3InProject(p *Project, names ...string) ([]GapPartCodegenDecision, error) {
	if p == nil {
		return nil, errors.New("gap_parts_v3: nil project")
	}
	decisions := make([]GapPartCodegenDecision, 0, len(names))
	lines := make([]string, 0, len(names))
	for _, name := range names {
		row := GapPartsV3ByName(name)
		if row == nil {
			return nil, fmt.Errorf("gap_parts_v3: 未知型号 %q", name)
		}
		d, err := DecideGapPartsV3Codegen(*row)
		if err != nil {
			return nil, err
		}
		if d.EmitDriver {
			return nil, fmt.Errorf("gap_parts_v3 %s: 无真实驱动却要求生成驱动代码", row.Name)
		}
		decisions = append(decisions, d)
		lines = append(lines, GapPartsV3CodegenAnnotation(*row, d))
	}
	if len(lines) > 0 {
		base := strings.TrimRight(p.BusinessCode, "\n")
		if base != "" {
			base += "\n"
		}
		p.BusinessCode = base + strings.Join(lines, "\n") + "\n"
	}
	return decisions, nil
}

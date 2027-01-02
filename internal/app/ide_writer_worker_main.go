//go:build ide_writer_worker

package app

import (
	"encoding/json"
	"fmt"
	"syscall/js"
)

func projectFromIDESnapshot(s ideProjectSnapshot) *Project {
	return &Project{
		Name:         s.Name,
		Chip:         s.Chip,
		BusinessCode: s.BusinessCode,
		Settings: ProjectSettings{
			TargetPlatform: s.Settings.TargetPlatform,
			Toolchain:      s.Settings.Toolchain,
			CStandard:      s.Settings.CStandard,
			OptLevel:       s.Settings.OptLevel,
			FloatABI:       s.Settings.FloatABI,
			Defines:        append([]string{}, s.Settings.Defines...),
			IncludePaths:   append([]string{}, s.Settings.IncludePaths...),
		},
		ResolvedIncludePaths:   append([]string{}, s.ResolvedIncludePaths...),
		HasLegacyStdPeriphTree: s.HasLegacyStdPeriphTree,
		HasCompatHALHeader:     s.HasCompatHALHeader,
	}
}

func layoutFromIDESnapshot(s ideLayoutSnapshot) platformLayout {
	return platformLayout{
		ProjectName: s.ProjectName,
		Device:      s.Device,
		Vendor:      s.Vendor,
		Core:        s.Core,
		CPUTag:      s.CPUTag,
		FlashKB:     s.FlashKB,
		RAMKB:       s.RAMKB,
		Sources:     append([]string{}, s.Sources...),
		IsCortexM:   s.IsCortexM,
		RealSDK:     s.RealSDK,
		DeviceMacro: s.DeviceMacro,
		Toolchain:   s.Toolchain,
	}
}

func runIDEWriterRequest(req ideWriterRequest) ideWriterResponse {
	if req.Chip != nil {
		workerChip = &ChipSpec{Name: req.Chip.Name, Core: req.Chip.Core, Vendor: req.Chip.Vendor, FlashKB: req.Chip.FlashKB, RAMKB: req.Chip.RAMKB}
	} else {
		workerChip = nil
	}
	var out []GeneratedFile
	addOut := func(f GeneratedFile) {
		for i := range out {
			if out[i].Path == f.Path {
				out[i] = f
				return
			}
		}
		out = append(out, f)
	}
	for _, job := range req.Jobs {
		p := projectFromIDESnapshot(job.Project)
		l := layoutFromIDESnapshot(job.Layout)
		switch job.Kind {
		case "keil_proj":
			name := l.ProjectName
			if name == "" {
				name = "tilemcu_project"
			}
			addOut(GeneratedFile{
				Path:    "MDK-ARM/" + name + ".uvprojx",
				Content: keilUVProjX(p, l, job.StartupASM, job.LinkerSCT),
			})
		case "keil_opt":
			name := l.ProjectName
			if name == "" {
				name = "tilemcu_project"
			}
			addOut(GeneratedFile{
				Path:    "MDK-ARM/" + name + ".uvoptx",
				Content: keilUVOptX(p, l, job.StartupASM),
			})
		case "iar":
			for _, f := range iarProjectFiles(p, l, job.Sources) {
				addOut(f)
			}
		case "cubeide":
			for _, f := range cubeIDEProjectFiles(p, l, job.LinkerPath) {
				addOut(f)
			}
		case "mounriver":
			for _, f := range mounRiverProjectFiles(p, l, job.LinkerPath, job.March, job.ABI, job.Includes, job.Defines, generatedFilesNeedPrintfFloat(req.Files)) {
				addOut(f)
			}
		default:
			return ideWriterResponse{Error: "未知的 IDE 导出任务：" + job.Kind}
		}
	}
	out = filterRealTargetFiles(out, req.Target)

	baseFiles := append([]GeneratedFile{}, req.Files...)
	for _, f := range out {
		replaced := false
		for i := range baseFiles {
			if baseFiles[i].Path == f.Path {
				baseFiles[i] = f
				replaced = true
				break
			}
		}
		if !replaced {
			baseFiles = append(baseFiles, f)
		}
	}
	if req.ExtraIDE && req.ExtraProject != nil {
		if req.ExtraLayout != nil {
			workerExtraLayout = layoutFromIDESnapshot(*req.ExtraLayout)
		}
		workerESP8266ComponentBSP = req.ESP8266ComponentBSP
		workerSTM32ArduinoBSP = req.STM32ArduinoBSP
		p := projectFromIDESnapshot(*req.ExtraProject)
		gen := &GeneratedProject{
			Files:        append([]GeneratedFile{}, baseFiles...),
			DeviceMacro:  req.DeviceMacro,
			FamilyDefine: req.FamilyDefine,
		}
		applyExtraIDEProject(p, gen)
		return ideWriterResponse{Files: gen.Files, ReplaceFiles: true}
	}
	return ideWriterResponse{Files: out}
}

func ideWriterWorkerHandler(_ js.Value, args []js.Value) any {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		raw, _ := json.Marshal(ideWriterResponse{Error: "IDE 导出请求格式错误"})
		return string(raw)
	}
	var req ideWriterRequest
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		raw, _ := json.Marshal(ideWriterResponse{Error: "IDE 导出请求解析失败：" + err.Error()})
		return string(raw)
	}
	var resp ideWriterResponse
	func() {
		defer func() {
			if r := recover(); r != nil {
				resp = ideWriterResponse{Error: fmt.Sprintf("IDE 工程生成异常：%v", r)}
			}
		}()
		resp = runIDEWriterRequest(req)
	}()
	raw, _ := json.Marshal(resp)
	return string(raw)
}

func main() {
	js.Global().Set("tilemcuRunIDEWriter", js.FuncOf(ideWriterWorkerHandler))
	select {}
}

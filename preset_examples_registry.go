//go:build !js

package main

// init 把 40 个毕业设计/课程设计题目注册到新建工程模板库的「示例库」分类。
// 每个模板都通过 buildExampleTemplate 用 TileMCU 原生积木搭建，目标芯片 STM32F103C8T6，
// 可直接生成 Keil 工程并编译下载。
func init() {
	all := make([]exSpec, 0, 40)
	all = append(all, exampleSpecs01...)
	all = append(all, exampleSpecs02...)
	all = append(all, exampleSpecs03...)
	all = append(all, exampleSpecs04...)
	for _, spec := range all {
		sp := spec
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID:          sp.ID,
			Name:        sp.Name,
			Category:    TemplateCategoryExamples,
			Badge:       sp.Badge,
			Chip:        "STM32F103C8T6",
			Description: sp.Desc,
			Build:       presetJSONBuilder(sp.ID),
		})
	}
}

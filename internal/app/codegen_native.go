//go:build !js

package app

func previewProjectInMemory(p *Project) *GeneratedProject {
	return GenerateProject(p)
}

func generateProjectForAILayout(p *Project) *GeneratedProject {
	return GenerateProjectForTarget(p)
}

func generateProjectForUISync(p *Project) *GeneratedProject {
	return GenerateProjectForTargetPreview(p)
}

func generateProjectForTargetForExport(p *Project) *GeneratedProject {
	return GenerateProjectForTarget(p)
}

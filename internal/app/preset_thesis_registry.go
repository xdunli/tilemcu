//go:build !js

package app

var thesisProjects = append(append(append([]uxSpec{}, thesisProjectsA...), thesisProjectsB...), thesisProjectsC...)

func init() {
	for _, s := range thesisProjects {
		s := s
		if uxSpecByID == nil {
			uxSpecByID = map[string]uxSpec{}
		}
		uxSpecByID[s.ID] = s
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID: s.ID, Name: s.Name, Category: TemplateCategoryExamples, Badge: s.Badge, Chip: s.Chip, Description: s.Desc,
			Build: presetJSONBuilder(s.ID),
		})
	}
}

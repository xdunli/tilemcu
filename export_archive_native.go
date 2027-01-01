//go:build !js

package main

func buildExportArchiveRuntime(p *Project, includeProjectDoc bool, suffix string, opts ExportOptions) (*ExportArchive, error) {
	return buildExportArchive(p, includeProjectDoc, suffix, opts)
}
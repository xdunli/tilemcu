//go:build !js

package main

func (a *App) startBrowserGeneratedPreview() {}

func (a *App) generatedPreviewLoading() bool { return false }

func (a *App) generatedPreviewFailure() string { return "" }
//go:build js && !codegen_worker

package main

func ensureDesktopSDKForProject(p *Project, progress func(string)) error { return nil }

func prefetchDesktopSDKPack(a *App, pack *SDKPack, force bool) {}

func requestDesktopSDKIndexRetry(a *App, force bool) {}

func startDesktopSDKIndexRefresh(app *App) {}

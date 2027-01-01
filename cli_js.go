//go:build js

package main

// The browser/WASM build has no command line; keep the shared main.go entry
// point compiling without pulling in desktop-only CLI tooling.
func runCLI(args []string) int           { return -1 }
func needsCLIConsole(args []string) bool { return false }

// Desktop-only sample project generators referenced from main(); the real
// implementations are excluded with //go:build !js so their large template
// builders never enter the browser WASM bundle.
func runLoRaPingPongGenerator(args []string) int  { return -1 }
func runRadioPingPongGenerator(args []string) int { return -1 }

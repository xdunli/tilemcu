//go:build !windows

package main

func hideConsoleForGUILaunch() {}

func hideConsoleForHeadlessLaunch() {}

func prepareGUIConsole() bool { return false }

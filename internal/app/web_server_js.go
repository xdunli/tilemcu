//go:build js

package app

func runHeadless(args []string) int { return -1 }

func hasHeadlessFlag(args []string) bool { return false }

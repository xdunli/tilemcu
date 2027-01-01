//go:build js

package main

func runHeadless(args []string) int { return -1 }

func hasHeadlessFlag(args []string) bool { return false }

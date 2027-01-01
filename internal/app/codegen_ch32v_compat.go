//go:build !js || codegen_worker

package app

import "tilemcu/internal/codegen"

func applyCH32VHardwareHooks(s string) string { return codegen.ApplyCH32VHardwareHooks(s) }

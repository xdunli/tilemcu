package codegen

import "strings"

func ChipIsCortexM(core string) bool {
	return strings.Contains(strings.ToLower(core), "cortex-m")
}

func ChipIs8051(core string) bool {
	low := strings.ToLower(core)
	return strings.Contains(low, "8051") || strings.Contains(low, "mcs-51") ||
		strings.Contains(low, "8xc251") || strings.Contains(low, "stc32") ||
		strings.Contains(low, "motor engine")
}

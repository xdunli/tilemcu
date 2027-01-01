//go:build js && !codegen_worker && !import_worker

package app

import "strconv"

// itoa is shared by browser UI files; desktop builds get it from import.go.
func itoa(n int) string { return strconv.Itoa(n) }

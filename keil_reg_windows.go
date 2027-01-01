//go:build windows

package main

import "golang.org/x/sys/windows/registry"

// keilRegistryC51Paths reads the installed Keil C51 tool directory from the
// registry (both 32-bit and native views, machine and user hives).
func keilRegistryC51Paths() []string {
	paths := []string{}
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Keil\Products\C51`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Keil\Products\C51`},
		{registry.CURRENT_USER, `SOFTWARE\Keil\Products\C51`},
	}
	for _, k := range keys {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		val, _, err := key.GetStringValue("Path")
		_ = key.Close()
		if err == nil && val != "" {
			paths = append(paths, val)
		}
	}
	return paths
}

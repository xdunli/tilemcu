//go:build js && !import_worker

package app

// Browser main module excludes reverse.go, but UI/block validation still calls
// isCIdentifier for generated variable names.
func isCIdentifier(s string) bool {
	if s == "" || !isASCIIIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return !cKeywords[s]
}

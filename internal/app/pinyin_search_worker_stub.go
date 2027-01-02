//go:build codegen_worker || import_worker || ai_worker

package app

import "strings"

// Worker builds do not ship the 196 KB pinyin dictionary: their internal
// lookups (model metadata, chip/board filters, template lists) only need
// literal matching. Keeping pinyin search in the main UI module saves a copy
// of the dictionary in every lazy worker.

func searchQueryTokens(query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	q = strings.NewReplacer("u:", "v", "ü", "v", "'", "", "’", "", "‘", "").Replace(q)
	return strings.Fields(q)
}

func searchTokensMatchText(text string, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}
	lower := strings.ToLower(text)
	for _, tok := range tokens {
		if tok != "" && !strings.Contains(lower, tok) {
			return false
		}
	}
	return true
}

func searchTextMatchesQuery(text, query string) bool {
	return searchTokensMatchText(text, searchQueryTokens(query))
}

func searchTokenMatchesText(lowerText, token string) bool {
	return token == "" || strings.Contains(lowerText, token)
}

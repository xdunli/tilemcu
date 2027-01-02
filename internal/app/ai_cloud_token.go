package app

import "sync"

// aiCloudAuthTokenStore keeps the current TileMCU cloud login bearer token in
// memory so built-in AI proxy requests can prove they belong to a real account.
// It is never written to project files or exported firmware.
var aiCloudAuthTokenStore struct {
	sync.RWMutex
	value string
}

func setAICloudAuthToken(token string) {
	token = stringsTrimBearer(token)
	aiCloudAuthTokenStore.Lock()
	aiCloudAuthTokenStore.value = token
	aiCloudAuthTokenStore.Unlock()
}

func aiCloudAuthToken() string {
	aiCloudAuthTokenStore.RLock()
	defer aiCloudAuthTokenStore.RUnlock()
	return aiCloudAuthTokenStore.value
}

func stringsTrimBearer(raw string) string {
	raw = trimSpaceASCII(raw)
	if len(raw) > 7 && (raw[:7] == "Bearer " || raw[:7] == "bearer ") {
		raw = trimSpaceASCII(raw[7:])
	}
	return raw
}

func trimSpaceASCII(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r' || s[start] == '\n') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}

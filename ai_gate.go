//go:build !js || ai_worker

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	aiGateClientHeader   = "X-TileMCU-Client"
	aiGateClientWeb      = "web"
	aiGateClientDesktop  = "desktop"
	aiGateHeaderName     = "X-TileMCU-Gate"
	aiGatePowHeaderName  = "X-TileMCU-Pow"
	aiGateChallengePath  = "/api/ai/challenge"
	aiGateChatPath       = "/api/ai/chat"
	aiGatePowPrefix      = "tilemcu-ai-pow-v1"
	aiGateMaxDifficulty  = 24
	aiGateMaxNonceHexLen = 16
)

// aiGateForceForTest lets unit tests exercise the remote gate against
// httptest loopback servers; production loopback headless calls bypass it.
var aiGateForceForTest bool

type aiGateChallengeResponse struct {
	V          int    `json:"v"`
	Challenge  string `json:"challenge"`
	Difficulty int    `json:"difficulty"`
}

// aiGateRequired reports whether an outgoing built-in proxy request must carry
// a proof-of-work gate header. Local headless servers on loopback stay simple
// (the key never leaves the local machine); public proxies require proof that
// the caller ran the browser/desktop client instead of a bare curl POST.
func aiGateRequired(endpoint, apiKey string, viaProxy bool) bool {
	if !viaProxy || strings.TrimSpace(apiKey) != "" {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Host == "" {
		return false
	}
	if !strings.HasSuffix(strings.TrimRight(u.Path, "/"), aiGateChatPath) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if !aiGateForceForTest {
		switch host {
		case "localhost", "127.0.0.1", "::1":
			return false
		}
	}
	return true
}

func aiGateChallengeURL(endpoint string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Host == "" {
		return "", errors.New("AI 代理地址无效")
	}
	trimmed := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(trimmed, aiGateChatPath) {
		return "", errors.New("AI 代理路径无效")
	}
	u.Path = strings.TrimSuffix(trimmed, aiGateChatPath) + aiGateChallengePath
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func aiGateParseChallenge(body []byte) (string, int, error) {
	var resp aiGateChallengeResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", 0, errors.New("内置 AI 校验响应不是合法 JSON")
	}
	token := strings.TrimSpace(resp.Challenge)
	if resp.V != 1 || token == "" || len(token) > 4096 {
		return "", 0, errors.New("内置 AI 校验响应格式无效")
	}
	if resp.Difficulty < 1 || resp.Difficulty > aiGateMaxDifficulty {
		return "", 0, errors.New("内置 AI 校验难度无效")
	}
	return token, resp.Difficulty, nil
}

func aiGateBodyDigestHex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// aiGatePowInput is the exact preimage hashed by both the Go client and the
// EdgeOne function: prefix, signed challenge, body SHA-256, nonce, one per line.
func aiGatePowInput(challenge string, body []byte, nonceHex string) []byte {
	digest := aiGateBodyDigestHex(body)
	out := make([]byte, 0, len(aiGatePowPrefix)+len(challenge)+len(digest)+len(nonceHex)+3)
	out = append(out, aiGatePowPrefix...)
	out = append(out, '\n')
	out = append(out, challenge...)
	out = append(out, '\n')
	out = append(out, digest...)
	out = append(out, '\n')
	out = append(out, nonceHex...)
	return out
}

func aiGateMeetsDifficulty(sum []byte, difficulty int) bool {
	if difficulty <= 0 {
		return true
	}
	if difficulty > len(sum)*8 {
		return false
	}
	full := difficulty / 8
	for i := 0; i < full; i++ {
		if sum[i] != 0 {
			return false
		}
	}
	if rem := difficulty % 8; rem > 0 {
		if sum[full]>>(8-rem) != 0 {
			return false
		}
	}
	return true
}

func solveAIGatePoW(ctx context.Context, challenge string, body []byte, difficulty int) (string, error) {
	if difficulty < 0 || difficulty > aiGateMaxDifficulty {
		return "", errors.New("内置 AI 校验难度无效")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	prefix := aiGatePowPrefix + "\n" + challenge + "\n" + aiGateBodyDigestHex(body) + "\n"
	buf := make([]byte, len(prefix), len(prefix)+aiGateMaxNonceHexLen)
	copy(buf, prefix)
	var numBuf [aiGateMaxNonceHexLen]byte
	for nonce := uint64(0); ; nonce++ {
		if nonce&0x3ff == 0 {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		num := strconv.AppendUint(numBuf[:0], nonce, 16)
		input := append(buf[:len(prefix)], num...)
		sum := sha256.Sum256(input)
		if aiGateMeetsDifficulty(sum[:], difficulty) {
			return string(num), nil
		}
		if nonce == ^uint64(0) {
			return "", fmt.Errorf("内置 AI 校验求解失败")
		}
	}
}

func verifyAIGatePoW(body []byte, challenge, nonceHex string, difficulty int) bool {
	if difficulty < 1 || difficulty > aiGateMaxDifficulty {
		return false
	}
	if len(nonceHex) == 0 || len(nonceHex) > aiGateMaxNonceHexLen {
		return false
	}
	for i := 0; i < len(nonceHex); i++ {
		c := nonceHex[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	sum := sha256.Sum256(aiGatePowInput(challenge, body, nonceHex))
	return aiGateMeetsDifficulty(sum[:], difficulty)
}
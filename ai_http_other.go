//go:build !js

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// aiChatHTTPPost sends one AI chat request from desktop/server builds. Browser
// builds use the JavaScript fetch transport in ai_http_js.go so the wasm binary
// does not pull in net/http, crypto/tls, crypto/x509 and the full HTTP stack.
func aiChatHTTPPost(reqCtx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
	headers := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
	}
	if apiKey != "" {
		headers["Authorization"] = "Bearer " + apiKey
		if viaProxy {
			// Some shared hosts strip Authorization before PHP; the same-origin
			// helper can also read this header and translate it back to Bearer.
			headers["X-AI-Key"] = apiKey
		}
	}
	if aiGateRequired(endpoint, apiKey, viaProxy) {
		challengeURL, err := aiGateChallengeURL(endpoint)
		if err != nil {
			return 0, nil, err
		}
		gateStatus, gateBody, err := aiDesktopFetch(reqCtx, "GET", challengeURL, map[string]string{
			"Accept":            "application/json",
			aiGateClientHeader: aiGateClientDesktop,
		}, nil, 32*1024)
		if err != nil {
			return 0, nil, err
		}
		if gateStatus < 200 || gateStatus >= 300 {
			return gateStatus, gateBody, nil
		}
		token, difficulty, err := aiGateParseChallenge(gateBody)
		if err != nil {
			return 0, nil, err
		}
		solution, err := solveAIGatePoW(reqCtx, token, payload, difficulty)
		if err != nil {
			return 0, nil, err
		}
		headers[aiGateHeaderName] = token
		headers[aiGatePowHeaderName] = solution
		headers[aiGateClientHeader] = aiGateClientDesktop
	}
	return aiDesktopFetch(reqCtx, "POST", endpoint, headers, payload, 4*1024*1024)
}

func aiDesktopFetch(reqCtx context.Context, method, endpoint string, headers map[string]string, payload []byte, maxResponseBytes int) (int, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, endpoint, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: aiRequestTimeout + 5*time.Second}
	if method == "GET" {
		client.Timeout = 20 * time.Second
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	limit := int64(4*1024*1024) + 1
	if maxResponseBytes > 0 {
		limit = int64(maxResponseBytes) + 1
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("读取 AI 响应失败：%w", err)
	}
	if maxResponseBytes > 0 && len(body) > maxResponseBytes {
		return resp.StatusCode, nil, fmt.Errorf("AI 响应内容超过限制")
	}
	return resp.StatusCode, body, nil
}
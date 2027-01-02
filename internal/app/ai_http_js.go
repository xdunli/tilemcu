//go:build js && ai_worker

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall/js"
)

// aiChatHTTPPost sends one AI chat request through the browser's fetch API.
// Keeping the network call in JS avoids linking net/http and its TLS/HTTP2/
// certificate stack into tilemcu.wasm.
func aiChatHTTPPost(reqCtx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool) (int, []byte, error) {
	return aiChatHTTPPostAuth(reqCtx, endpoint, apiKey, payload, viaProxy, aiCloudAuthToken())
}

func aiChatHTTPPostAuth(reqCtx context.Context, endpoint, apiKey string, payload []byte, viaProxy bool, cloudToken string) (int, []byte, error) {
	cloudToken = stringsTrimBearer(cloudToken)
	builtinProxy := viaProxy && strings.TrimSpace(apiKey) == ""
	if builtinProxy && cloudToken == "" {
		return 401, []byte(`{"error":{"code":"AUTH_REQUIRED","message":"请先登录 TileMCU 账号后再使用内置 AI"}}`), nil
	}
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
	} else if builtinProxy {
		headers["Authorization"] = "Bearer " + cloudToken
	}
	if aiGateRequired(endpoint, apiKey, viaProxy) {
		challengeURL, err := aiGateChallengeURL(endpoint)
		if err != nil {
			return 0, nil, err
		}
		challengeHeaders := map[string]string{
			"Accept":           "application/json",
			aiGateClientHeader: aiGateClientWeb,
		}
		if authz := headers["Authorization"]; authz != "" {
			challengeHeaders["Authorization"] = authz
		}
		gateStatus, gateBody, err := aiBrowserFetch(reqCtx, "GET", challengeURL, challengeHeaders, nil, 32*1024)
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
		headers[aiGateClientHeader] = aiGateClientWeb
	}
	return aiBrowserFetch(reqCtx, "POST", endpoint, headers, payload, 4*1024*1024)
}

func aiBrowserFetch(reqCtx context.Context, method, endpoint string, headers map[string]string, payload []byte, maxResponseBytes int) (int, []byte, error) {
	if reqCtx.Err() != nil {
		return 0, nil, reqCtx.Err()
	}
	jsHeaders := js.Global().Get("Object").New()
	for k, v := range headers {
		jsHeaders.Set(k, v)
	}
	opts := js.Global().Get("Object").New()
	opts.Set("method", method)
	opts.Set("headers", jsHeaders)
	if payload != nil {
		body := js.Global().Get("Uint8Array").New(len(payload))
		js.CopyBytesToJS(body, payload)
		opts.Set("body", body)
	}
	opts.Set("cache", "no-store")
	opts.Set("credentials", "same-origin")

	controller := js.Global().Get("AbortController").New()
	opts.Set("signal", controller.Get("signal"))
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-reqCtx.Done():
			controller.Call("abort")
		case <-done:
		}
	}()

	respVal, err := awaitBrowserPromise(js.Global().Call("fetch", endpoint, opts))
	if err != nil {
		if reqCtx.Err() != nil {
			return 0, nil, reqCtx.Err()
		}
		return 0, nil, err
	}
	if respVal.Type() != js.TypeObject {
		return 0, nil, errors.New("AI 接口返回了异常响应")
	}
	status := respVal.Get("status").Int()
	bufPromise := respVal.Call("arrayBuffer")
	bufVal, err := awaitBrowserPromise(bufPromise)
	if err != nil {
		if reqCtx.Err() != nil {
			return 0, nil, reqCtx.Err()
		}
		return status, nil, fmt.Errorf("读取 AI 响应失败：%w", err)
	}
	if bufVal.Type() != js.TypeObject {
		return status, nil, errors.New("读取 AI 响应失败：响应内容为空")
	}
	n := bufVal.Get("byteLength").Int()
	if n < 0 {
		n = 0
	}
	if maxResponseBytes > 0 && n > maxResponseBytes {
		return status, nil, errors.New("AI 响应内容超过限制")
	}
	out := make([]byte, n)
	if n > 0 {
		js.CopyBytesToGo(out, js.Global().Get("Uint8Array").New(bufVal))
	}
	return status, out, nil
}

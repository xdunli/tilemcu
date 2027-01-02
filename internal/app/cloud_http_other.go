//go:build !js

package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var cloudHTTPClient = &http.Client{Timeout: 25 * time.Second}

// cloudHTTPRequest sends one API request from desktop builds and returns the
// HTTP status and raw response body.
func cloudHTTPRequest(method, fullURL, token string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequest(method, fullURL, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", tileMCUAPIUserAgent)
	req.Header.Set("Cache-Control", "no-store")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := cloudHTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	limit := int64(maxCloudJSONResponse) + 1
	if method == "GET" && strings.Contains(fullURL, "/download") {
		limit = int64(32*1024*1024) + 1
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if int64(len(raw)) > limit-1 {
		return resp.StatusCode, nil, errCloudResponseTooLarge
	}
	return resp.StatusCode, raw, nil
}

// cloudDownloadUpdateFile downloads an installer to destPath with a generous
// timeout and a hard size ceiling. The caller verifies SHA-256 afterwards.
func cloudDownloadUpdateFile(fullURL, destPath string) error {
	fullURL = strings.TrimSpace(fullURL)
	if !strings.HasPrefix(fullURL, "https://") && !strings.HasPrefix(fullURL, "http://") {
		return errors.New("下载地址无效")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 20 * time.Minute}
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", tileMCUAPIUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("下载服务器返回 HTTP %d", resp.StatusCode)
	}
	tmp := destPath + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	const maxBytes = int64(512 * 1024 * 1024)
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if n > maxBytes {
		_ = os.Remove(tmp)
		return errors.New("安装包体积超过 512 MB 上限")
	}
	if n == 0 {
		_ = os.Remove(tmp)
		return errors.New("下载到的安装包为空")
	}
	if err := os.Rename(tmp, destPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

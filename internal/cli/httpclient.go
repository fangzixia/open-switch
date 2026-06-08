// httpclient.go CLI：解析 API 基址并发送带 Admin Token 的 HTTP 请求。
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// resolveBaseURL 解析 HTTP API 基址：显式 --url 或从 config.http.listen 推导。
func resolveBaseURL(flag string) (string, error) {
	if flag != "" {
		return strings.TrimSuffix(flag, "/"), nil
	}
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	listen := cfg.HTTP.Listen
	// ":8080" 形式监听时默认连本机。
	if strings.HasPrefix(listen, ":") {
		return "http://127.0.0.1" + listen, nil
	}
	if strings.Contains(listen, "://") {
		return strings.TrimSuffix(listen, "/"), nil
	}
	return "http://" + strings.TrimSuffix(listen, "/"), nil
}

// adminToken 返回 --token 或配置文件中的 admin.token。
func adminToken(flag string) (string, error) {
	if flag != "" {
		return flag, nil
	}
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	return cfg.Admin.Token, nil
}

// httpDo 发送 JSON 请求并在需要时附加 X-Admin-Token。
func httpDo(ctx context.Context, method, url string, body any, token string) (*http.Response, []byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rdr)
	if err != nil {
		return nil, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Admin-Token", token)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp, nil, err
	}
	return resp, data, nil
}

// httpExpectOK 将非 2xx 响应转为 error。
func httpExpectOK(resp *http.Response, data []byte) error {
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return nil
}

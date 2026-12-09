package bili

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func parseJSON(data []byte, v interface{}) error {
	trimmed := bytes.TrimSpace(data)
	// B站風控回傳的是 HTML 驗證頁（常見 HTTP 412），而不是 JSON。直接報告
	// 原因，避免把整段 HTML 塞進錯誤訊息。
	if len(trimmed) > 0 && trimmed[0] == '<' {
		return fmt.Errorf("B站風控攔截：伺服器回傳 HTML 驗證頁而非 JSON，請稍後再試或重新登入帳號")
	}
	if len(trimmed) == 0 {
		return fmt.Errorf("B站 API 回傳空的回應")
	}
	if err := json.Unmarshal(trimmed, v); err != nil {
		return fmt.Errorf("JSON 解析失敗: %v (前 120 字元: %s)", err, snippet(trimmed, 120))
	}
	return nil
}

// isHTMLResponse reports whether the API returned an HTML page (risk control)
// instead of JSON. Used by callers that need to retry on a blocked response.
func isHTMLResponse(data []byte) bool {
	t := bytes.TrimSpace(data)
	return len(t) > 0 && t[0] == '<'
}

func snippet(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

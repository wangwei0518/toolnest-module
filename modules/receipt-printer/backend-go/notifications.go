package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

func notificationTest(platformURL, token string) http.HandlerFunc {
	client := &http.Client{
		Timeout:       22 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		message := qqTestResult(r, client, platformURL, token)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": message})
	}
}

func qqTestResult(r *http.Request, client *http.Client, platformURL, token string) string {
	if strings.TrimSpace(platformURL) == "" {
		return "平台通知服务未配置，测试未发送。"
	}
	const payload = `{"title":"【测试】小票打印机","content":"这是来自小票打印机的 QQ Bot 文字通知测试。","level":"info","event_type":"receipt_printer.notification_test","source_type":"receipt_printer","related_url":"/modules/receipt-printer","channels":["qqbot"]}`
	endpoint := strings.TrimRight(platformURL, "/") + "/internal/modules/receipt-printer/notifications"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, strings.NewReader(payload))
	if err != nil {
		return "平台通知服务地址无效，测试未发送。"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-ToolNest-Internal-Token", token)
	res, err := client.Do(req)
	if err != nil {
		return "未收到平台响应，请检查通知中心的投递记录。"
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "平台通知服务返回异常，请检查通知中心。"
	}
	var result struct {
		Deliveries []struct {
			Channel string `json:"channel"`
			Status  string `json:"status"`
		} `json:"deliveries"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result) != nil || result.Deliveries == nil {
		return "无法读取平台投递结果，请检查通知中心。"
	}
	for _, delivery := range result.Deliveries {
		if delivery.Channel != "qqbot" {
			continue
		}
		switch delivery.Status {
		case "success", "sent":
			return "QQ Bot 文字测试已发送。"
		case "skipped":
			return "QQ Bot 渠道未启用，测试未发送。"
		case "failed":
			return "QQ Bot 投递失败，请查看通知中心的失败原因。"
		}
		return "QQ Bot 投递状态未知，请查看通知中心。"
	}
	return "本次测试未投递，请检查平台通知系统和 QQ Bot 设置。"
}

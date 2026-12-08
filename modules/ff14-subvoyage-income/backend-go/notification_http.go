package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const noticeModuleID = "ff14-subvoyage-income"

type noticeClient struct {
	endpoint string
	token    string
	http     *http.Client
}

func newNoticeClient(apiBase, moduleID, token string) noticeClient {
	client := noticeClient{token: token, http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if base := strings.TrimSpace(apiBase); base != "" {
		client.endpoint = strings.TrimRight(base, "/") + "/internal/modules/" + url.PathEscape(moduleID) + "/notifications"
	}
	return client
}

type noticeDelivery struct {
	Channel string `json:"channel"`
	Status  string `json:"status"`
}

type noticeReceipt struct {
	NotificationID *string          `json:"notification_id"`
	Deliveries     []noticeDelivery `json:"deliveries"`
	State          string           `json:"state"`
	Message        string           `json:"message,omitempty"`
}

func (c noticeClient) send(ctx context.Context, event, sourceID string, message renderedNotice) noticeReceipt {
	failed := func(state, detail string) noticeReceipt {
		return noticeReceipt{State: state, Message: detail, Deliveries: []noticeDelivery{}}
	}
	if c.endpoint == "" {
		return failed("failed", "平台通知 SDK 地址未配置")
	}
	payload, err := json.Marshal(map[string]string{
		"event_type": event, "source_type": "subvoyage", "source_id": sourceID, "level": "info",
		"title": message.Title, "content": message.Body, "related_url": "/modules/" + noticeModuleID,
	})
	if err != nil {
		return failed("failed", "通知请求生成失败")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return failed("failed", "平台通知 SDK 地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-ToolNest-Internal-Token", c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return failed("unknown", "未收到平台响应，投递结果未知")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		state := "failed"
		if res.StatusCode >= 500 {
			state = "unknown"
		}
		return failed(state, fmt.Sprintf("平台通知 SDK 返回 HTTP %d", res.StatusCode))
	}
	var result noticeReceipt
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result); err != nil || result.Deliveries == nil {
		return failed("unknown", "平台返回的投递结果无法读取")
	}
	result.State = "processed"
	if result.NotificationID == nil && len(result.Deliveries) == 0 {
		result.State, result.Message = "skipped", "平台当前没有可投递的默认通知渠道"
	}
	return result
}

func (s *server) noticeWorker(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		job, err := s.store.claimNotice(ctx, s.now())
		if err != nil && ctx.Err() == nil {
			log.Printf("could not claim subvoyage notification: %v", err)
		}
		if job != nil {
			s.dispatchNotice(ctx, job)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *server) dispatchNotice(ctx context.Context, job *noticeJob) {
	result := noticeReceipt{State: "failed"}
	if job.renderError != nil {
		result.Message = "通知模板渲染失败"
	} else {
		result = s.notifier.send(ctx, "subvoyage."+string(job.kind), job.id, job.message)
	}
	saved, _ := json.Marshal(result)
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.store.finishNotice(finish, job.id, result.State, string(saved)); err != nil {
		log.Printf("could not save subvoyage notification result: %v", err)
	}
}

func (s *server) getNoticeSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := readNoticeSettings(r.Context(), s.store.db)
	if err != nil {
		failure(w, err)
		return
	}
	writeJSON(w, 200, map[string]noticeSettings{"settings": settings, "defaults": defaultNoticeSettings()})
}

func (s *server) putNoticeSettings(w http.ResponseWriter, r *http.Request) {
	var settings noticeSettings
	if !decode(w, r, &settings) {
		return
	}
	if err := settings.validate(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := s.store.updateNoticeSettings(r.Context(), settings, s.now()); err != nil {
		failure(w, err)
		return
	}
	writeJSON(w, 200, settings)
}

func (s *server) draftNotice(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Kind     noticeKind     `json:"kind"`
		Template noticeTemplate `json:"template"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Kind != incomeNotice && input.Kind != returnNotice {
		fail(w, 400, "通知类型无效")
		return
	}
	message, err := renderNotice(input.Template, sampleNotice(input.Kind))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if r.URL.Path == "/notification-settings/preview" {
		writeJSON(w, 200, message)
		return
	}
	message.Title = "【测试】" + message.Title
	if len([]rune(message.Title)) > noticeLimit {
		fail(w, 400, "加上测试标记后标题超过 4000 字符")
		return
	}
	result := s.notifier.send(r.Context(), "subvoyage."+string(input.Kind)+".test", "test:"+rand.Text(), message)
	writeJSON(w, 200, result)
}

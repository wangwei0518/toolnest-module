package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

type line struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	Price    int64  `json:"unit_price_fen"`
}
type receipt struct {
	Version  int    `json:"version"`
	Shop     string `json:"shop"`
	Currency string `json:"currency"`
	Items    []line `json:"items"`
}
type draftCommand struct {
	receipt
	Operation, Revision string
	Target              string `json:"workflow_id"`
	Invocation          string `json:"invocation_id"`
	Plan                string `json:"plan_id"`
	Deadline            int64
}
type draft struct {
	Receipt receipt `json:"receipt"`
	Date    string  `json:"date"`
	Total   int64   `json:"total_fen"`
}

func label(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && utf8.RuneCountInString(s) <= 32 && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func (v receipt) validate() (ai.Result, error) {
	if v.Version != 1 || v.Currency != "CNY" || !label(v.Shop) || len(v.Items) < 1 || len(v.Items) > 20 {
		return nil, ai.ErrQuery
	}
	var total int64
	var sums []int64
	for _, item := range v.Items {
		if !label(item.Name) || item.Quantity < 1 || item.Quantity > 999 || item.Price < 0 || item.Price > 99999999 {
			return nil, ai.ErrQuery
		}
		sum := item.Quantity * item.Price
		sums = append(sums, sum)
		total += sum
	}
	return ai.Result{"currency": "CNY", "total_fen": total, "line_totals_fen": sums, "saved": false, "printed": false}, nil
}
func money(n int64) string { return fmt.Sprintf("¥%d.%02d", n/100, n%100) }
func owner(r ai.Reader) string {
	id := strconv.FormatInt(r.ActorID, 10)
	if r.ActorID <= 0 || len(r.IDs) != 1 || r.IDs[0] != id {
		return ""
	}
	return id
}

var draftID = regexp.MustCompile("^[0-9a-f]{64}$")

func registerReceipts(m *http.ServeMux, token, dir string) {
	registerExports(m, token, dir)
	ai.RegisterScopes(m, token, map[string]map[string]ai.Handler{
		"receipt.read": {"validate_v1": ai.Bind(func(_ context.Context, r ai.Reader, v receipt) (ai.Result, error) {
			if owner(r) == "" {
				return nil, ai.ErrQuery
			}
			return v.validate()
		})},
		"receipt.draft.write": {"business_v1": ai.Bind(func(_ context.Context, r ai.Reader, c draftCommand) (ai.Result, error) {
			return c.apply(dir, owner(r))
		})},
	})
	m.HandleFunc("GET /drafts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		uid, e := strconv.ParseInt(r.Header.Get("X-Toolnest-User-Id"), 10, 64)
		w.Header().Set("Cache-Control", "private, no-store")
		if dir == "" || e != nil || uid <= 0 || !draftID.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		data, e := os.ReadFile(filepath.Join(dir, "drafts", strconv.FormatInt(uid, 10), id+".json"))
		if e != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
}
func (c draftCommand) apply(dir, user string) (ai.Result, error) {
	if dir == "" || user == "" || c.Target != user {
		return nil, ai.ErrQuery
	}
	folder := filepath.Join(dir, "drafts", user)
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(user+"/"+c.Plan+"/"+c.Invocation)))
	dest := filepath.Join(folder, id+".json")
	if c.Operation != "preview" && (c.Invocation == "" || c.Plan == "") {
		return nil, ai.ErrQuery
	}
	result := ai.Result{"status": "succeeded", "draft_id": id, "preview_path": "/modules/receipt-printer?draft=" + id, "saved": true, "printed": false}
	if c.Operation == "receipt" {
		if _, e := os.Stat(dest); e != nil {
			return nil, e
		}
		return result, nil
	}
	checked, e := c.validate()
	if e != nil {
		return nil, e
	}
	total := checked["total_fen"].(int64)
	lines := []string{"保存个人小票草稿 · " + c.Shop, "人民币 CNY · 不打印、不导出、不发送通知"}
	for _, i := range c.Items {
		lines = append(lines, fmt.Sprintf("%s × %d · 单价 %s · 小计 %s", i.Name, i.Quantity, money(i.Price), money(i.Price*i.Quantity)))
	}
	lines = append(lines, "合计 "+money(total))
	data, _ := json.Marshal(c.receipt)
	rev := fmt.Sprintf("%x", sha256.Sum256(data))
	if c.Operation == "preview" {
		return ai.Result{"workflow_id": user, "revision": rev, "lines": lines}, nil
	}
	if c.Operation != "execute" || c.Revision != rev {
		return nil, ai.ErrQuery
	}
	if time.Now().Unix() >= c.Deadline {
		return ai.Result{"status": "expired"}, nil
	}
	if e = os.MkdirAll(folder, 0700); e != nil {
		return nil, e
	}
	file, e := os.CreateTemp(folder, ".draft-*")
	if e != nil {
		return nil, e
	}
	defer os.Remove(file.Name())
	e = json.NewEncoder(file).Encode(draft{c.receipt, time.Now().Format(time.DateOnly), total})
	if e == nil {
		e = file.Sync()
	}
	if closeErr := file.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return nil, e
	}
	// Only publish a complete file. A retry cannot replace an earlier receipt.
	if e = os.Link(file.Name(), dest); e != nil && !os.IsExist(e) {
		return nil, e
	}
	return result, nil
}

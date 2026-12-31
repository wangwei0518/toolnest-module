package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *store) registerAI(m *http.ServeMux, token string) {
	m.HandleFunc("GET /ai-assets/{id}/{asset}", func(w http.ResponseWriter, r *http.Request) {
		owner := r.Header.Get("X-ToolNest-User-Id")
		expires, err := strconv.ParseInt(r.URL.Query().Get("expires"), 10, 64)
		asset := r.PathValue("asset")
		if err != nil || expires <= time.Now().Unix() || (asset != "preview" && asset != "export") {
			http.NotFound(w, r)
			return
		}
		row, err := s.get(owner, r.PathValue("id"))
		if err != nil || !hmac.Equal([]byte(r.URL.Query().Get("sig")), []byte(assetSignature(owner, row, asset, expires))) {
			http.NotFound(w, r)
			return
		}
		if err = s.serveAsset(w, r, owner, row); err != nil {
			sendError(w, err)
		}
	})
	ai.Actions(m, token, wallpaperActions, s.aiBatch)
	ai.Business(m, token, "wallpaper.read", "wallpaper.write", []string{"list", "get", "job_get"}, s.aiRead, s.aiRender)
	ai.RegisterUpload(m, token, "wallpaper.create", func() int64 { return 16 << 20 }, s.aiRender)
}

var assetSecret = []byte(rand.Text())

func assetSignature(owner string, r record, asset string, expires int64) string {
	mac := hmac.New(sha256.New, assetSecret)
	fmt.Fprintf(mac, "%s/%s/%s/%s/%d", owner, r.ID, revisionOf(r), asset, expires)
	return fmt.Sprintf("%x", mac.Sum(nil))
}
func revisionOf(r record) string {
	if r.JobID != nil {
		return *r.JobID
	}
	return r.UpdatedAt
}
func (s *store) aiRead(_ context.Context, owner, name string, q ai.Query) (ai.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "job_get" {
		j, ok := s.jobs[jobKey{owner, q.ID}]
		if !ok {
			return nil, ai.ErrQuery
		}
		return ai.Page([]ai.Result{{"id": j.ID, "wallpaper_id": j.WallpaperID, "progress": j.Progress, "state": j.State}}, 0), nil
	}
	records, e := s.readIndex(owner)
	if e != nil {
		return nil, e
	}
	rows := []ai.Result{}
	for _, r := range records {
		if name == "get" && r.ID != q.ID {
			continue
		}
		rows = append(rows, ai.Result{"id": r.ID, "title": r.Title, "width": r.Width, "height": r.Height, "state": r.State, "job_id": r.JobID, "crop": r.Crop, "format": r.Format, "revision": revisionOf(r)})
		if name == "get" && r.State == "ready" {
			expires := time.Now().Add(2 * time.Minute).Unix()
			for _, asset := range []string{"preview", "export"} {
				rows[len(rows)-1][asset+"_ref"] = fmt.Sprintf("/api/v1/modules/xiaomi-rear-wallpaper/ai-assets/%s/%s?expires=%d&sig=%s", r.ID, asset, expires, assetSignature(owner, r, asset, expires))
			}
		}
	}
	if name == "get" && len(rows) == 0 {
		return nil, ai.ErrQuery
	}
	return ai.Page(rows, q.Offset), nil
}
func renderReceipt(id, job string) ai.Result {
	return ai.Result{"status": "succeeded", "wallpaper_id": id, "job_id": job}
}
func (s *store) aiRender(_ context.Context, owner string, c ai.Command) (ai.Result, error) {
	if c.Operation == "receipt" {
		records, e := s.readIndex(owner)
		if e != nil {
			return nil, e
		}
		for _, r := range records {
			if r.Invocation == c.Invocation && r.JobID != nil {
				return renderReceipt(r.ID, *r.JobID), nil
			}
		}
		return nil, ai.ErrQuery
	}
	form := upload{invocation: c.Invocation}
	var lines []string
	if c.Ref != "" {
		if c.Stream != nil {
			data, err := io.ReadAll(io.LimitReader(c.Stream, (16<<20)+1))
			if err != nil || int64(len(data)) != c.Size || len(data) > 16<<20 {
				return nil, ai.ErrQuery
			}
			c.Data = data
		}
		info, e := inspectImage(c.Data)
		if e != nil || info.format != "jpg" && info.format != "png" || info.width*info.height > 16000000 || strings.TrimSpace(c.Title) == "" || strings.ContainsAny(c.Title, "/\\\r\n") || len(c.Title) > 80 {
			return nil, ai.ErrQuery
		}
		form.name = c.Title + "." + info.format
		form.source = c.Data
		lines = []string{"创建静态壁纸 · " + c.Title, fmt.Sprintf("%s · %d × %d · %d B", c.Name, info.width, info.height, c.Size), "SHA-256 " + c.Digest}
	} else {
		r, e := s.get(owner, c.Wallpaper)
		if e != nil || r.State == "processing" || r.MotionPhoto || r.Frames > 1 || r.Width*r.Height > 16000000 {
			return nil, ai.ErrQuery
		}
		if c.Expected != revisionOf(r) {
			if c.Operation == "execute" {
				return ai.Result{"status": "revision_conflict"}, nil
			}
			return nil, ai.ErrQuery
		}
		w, h := float64(r.Width), float64(r.Height)
		crop, e := normalizeCrop(&cropRect{c.X / w, c.Y / h, c.Width / w, c.Height / h}, r.Width, r.Height)
		if e != nil {
			return nil, e
		}
		form.crop = &crop
		form.expected = revisionOf(r)
		lines = []string{"重新裁剪 · " + r.Title, r.ID, "当前版本 " + form.expected, fmt.Sprintf("像素矩形 (%g, %g) %g × %g", c.X, c.Y, c.Width, c.Height)}
	}
	if out := c.Check(c.Preview(lines)); out != nil {
		return out, nil
	}
	var res uploadResult
	var err error
	if c.Ref != "" {
		res, err = s.create(owner, form)
	} else {
		res, err = s.update(owner, c.Wallpaper, form)
	}
	if err != nil {
		return nil, err
	}
	return renderReceipt(res.Job.WallpaperID, res.Job.ID), nil
}

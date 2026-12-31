package main

import (
	"context"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"path/filepath"
	"time"
)

var wallpaperActions = []ai.Action{
	{Name: "export_part", Scope: "wallpaper.export.read", Effect: "read", Title: "分块读取本人已完成壁纸的成品"},
	{Name: "batch_crop", Scope: "wallpaper.batch.crop", Effect: "write", Title: "按同一归一化矩形批量裁剪本人静态壁纸"},
}

func (s *store) aiBatch(ctx context.Context, r ai.Reader, spec ai.Action, q ai.Request) (ai.Result, error) {
	if !q.Personal(r) {
		return nil, ai.ErrQuery
	}
	owner := q.Target
	s.mu.Lock()
	defer s.mu.Unlock()
	records, e := s.readIndex(owner)
	if e != nil {
		return nil, e
	}
	if spec.Name == "export_part" {
		i := findRecord(records, q.Text("wallpaper_id"))
		if i < 0 {
			return nil, ai.ErrQuery
		}
		v := records[i]
		if v.State != "ready" || revisionOf(v) != q.Text("revision") {
			return nil, ai.ErrQuery
		}
		name := "wallpaper." + v.outputFormat()
		return q.FilePart(filepath.Join(s.recordDir(owner, v), name), name, revisionOf(v))
	}
	receipt := func() (ai.Result, error) {
		var jobs []ai.Result
		for _, v := range records {
			if v.Invocation == q.Invocation && v.JobID != nil {
				jobs = append(jobs, ai.Result{"wallpaper_id": v.ID, "job_id": *v.JobID})
			}
		}
		if len(jobs) < 2 {
			return nil, ai.ErrQuery
		}
		return ai.Result{"status": "succeeded", "jobs": jobs}, nil
	}
	if q.Operation == "receipt" {
		return receipt()
	}
	ids, e := q.IDs(10)
	if e != nil {
		return nil, e
	}
	crop := cropRect{q.Number("x"), q.Number("y"), q.Number("width"), q.Number("height")}
	lines := []string{fmt.Sprintf("批量裁剪 %d 张静态壁纸 · 矩形 %v", len(ids), crop)}
	var updated []record
	var old []jobKey
	for _, id := range ids {
		i := findRecord(records, id)
		if i < 0 {
			return nil, ai.ErrQuery
		}
		v := records[i]
		if v.State != "ready" || v.MotionPhoto || v.Frames > 1 || v.Width*v.Height > 16000000 || v.JobID == nil {
			return nil, ai.ErrQuery
		}
		rect, err := normalizeCrop(&crop, v.Width, v.Height)
		if err != nil {
			return nil, err
		}
		lines = append(lines, fmt.Sprintf("%s · %s · %s", id, v.Title, revisionOf(v)))
		old = append(old, jobKey{owner, *v.JobID})
		job := makeUUID()
		v.Invocation, v.Crop, v.State, v.Error, v.JobID, v.UpdatedAt = q.Invocation, rect, "processing", nil, &job, now()
		records[i] = v
		updated = append(updated, v)
	}
	rev := ai.Hash(lines)
	if q.Operation == "preview" {
		return q.Preview(rev, lines...), nil
	}
	if q.Revision != rev || ctx.Err() != nil || time.Now().Unix() >= q.Deadline {
		return ai.Result{"status": "revision_conflict"}, nil
	}
	if e = s.writeIndex(owner, records); e != nil {
		return nil, e
	}
	for i, v := range updated {
		delete(s.jobs, old[i])
		s.schedule(owner, v)
	}
	return receipt()
}

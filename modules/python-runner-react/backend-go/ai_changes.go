package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type preparedChange func() (ai.Result, error)
type approvedProject struct{}

func (a projectAI) prepare(ctx context.Context, p project, s ai.Action, q ai.Request, u *ai.Command) (string, []string, preparedChange, func(), error) {
	invalid := func() (string, []string, preparedChange, func(), error) { return "", nil, nil, nil, ai.ErrQuery }
	base := projectRevision(p)
	if q.Text("revision") != "" && q.Text("revision") != base {
		return invalid()
	}
	parts := []any{base, s.Scope, q.Input}
	lines := []string{}
	var apply preparedChange
	var cleanup func()
	task := q.Text("task_id")
	switch s.Name {
	case "execution_stop":
		id := q.Text("execution_id")
		var state string
		err := a.db.QueryRow(ctx, `SELECT status FROM pr_executions WHERE id=$1 AND project_id=$2 AND trigger_id=$3 AND trigger_type='schedule' AND source_type='archive'`, id, p.ID, task).Scan(&state)
		a.executions.mu.Lock()
		running := a.executions.running[id] != nil
		a.executions.mu.Unlock()
		if err != nil || !running || state != "running" {
			return invalid()
		}
		lines = append(lines, "任务 "+task, "执行 "+id)
		apply = func() (ai.Result, error) {
			_, err := a.executions.stop(ctx, id)
			return ai.Result{"execution_id": id, "stop_requested": true}, err
		}
	case "persistent_start", "persistent_stop":
		raw, err := a.daemon.get(ctx, task)
		var t persistentTask
		if err != nil || json.Unmarshal(raw, &t) != nil || t.Source.Type != "archive" || t.ID != task {
			return invalid()
		}
		id := t.Source.ProjectID
		if id == "" {
			id = t.Source.UploadID
		}
		if id != p.ID {
			return invalid()
		}
		parts = append(parts, raw)
		lines = append(lines, "常驻任务 "+task, "入口 "+t.Source.EntryFile)
		if s.Name == "persistent_start" {
			policy := normalizeNotification(t.Notification)
			env, err := aiEnvironmentDigest(ctx, a.db, p.ID)
			if err != nil || policy.NotifyOnFailure || policy.NotifyOnSuccess || policy.NotifyOnRecovered || policy.ForwardOutputOnSuccess || t.Policy != "never" || t.Runtime != "project_venv" || t.Status != "stopped" || t.Directory != nil && *t.Directory != "" || len(t.Args) != 0 || t.Source.Code != "" || t.Source.EntryFile == "" {
				return invalid()
			}
			scan, e := a.projects.loadProjectScan(ctx, p)
			if e != nil || scan.RiskLevel != "low" {
				return invalid()
			}
			parts = append(parts, env, scan.ID)
			lines = append(lines, "使用项目虚拟环境，无参数和自动重启，可能访问文件与网络", "源码 "+p.SourceHash)
			guard := approvedRun{p.ReleaseID, p.SourceHash, env}
			apply = func() (ai.Result, error) {
				return ai.Result{"task_id": task}, a.daemon.startLocked(context.WithValue(ctx, approvedProject{}, guard), task)
			}
		} else {
			if a.daemon.active[task] == nil && a.daemon.restarts[task] == nil {
				return invalid()
			}
			apply = func() (ai.Result, error) { return ai.Result{"task_id": task}, a.daemon.stopLocked(ctx, task) }
		}
	case "schedule_create", "check":
		entry := ""
		for _, name := range p.Metadata.PythonFiles {
			if ai.Hash(name) == q.Text("entry_id") {
				entry = name
				break
			}
		}
		if entry == "" {
			return invalid()
		}
		lines = append(lines, "入口 "+entry)
		if s.Name == "schedule_create" {
			name, cron := q.Text("name"), q.Text("cron")
			if _, err := scheduleNext("cron", &cron, nil, "UTC", time.Now()); err != nil || strings.TrimSpace(name) == "" {
				return invalid()
			}
			lines = append(lines, name, "UTC "+cron, "默认停用，通知关闭")
			apply = func() (ai.Result, error) {
				enabled := false
				raw, err := a.save(ctx, "", scheduleInput{Name: name, Source: executionSource{Type: "archive", ProjectID: p.ID, EntryFile: entry}, Type: "cron", Expression: &cron, Timezone: "UTC", Timeout: 60, Args: []string{}, Enabled: &enabled, Notification: map[string]any{"notify_on_failure": false}})
				if err != nil {
					return nil, err
				}
				var result schedule
				if json.Unmarshal(raw, &result) != nil || result.ID == "" {
					return nil, ai.ErrQuery
				}
				return ai.Result{"task_id": result.ID, "enabled": false}, nil
			}
		} else {
			root, e := os.OpenRoot(p.Root)
			if e != nil {
				return invalid()
			}
			defer root.Close()
			code, e := readProjectScanFile(root, entry, 1<<20)
			if e != nil || len(code) > 1<<20 {
				return invalid()
			}
			parts = append(parts, ai.Hash(code))
			lines = append(lines, "隔离编译检查，不执行模块内容")
			apply = func() (ai.Result, error) {
				dir, e := os.MkdirTemp("", "tn-check-*")
				if e != nil {
					return nil, e
				}
				defer os.RemoveAll(dir)
				run, cancel := context.WithTimeout(ctx, 4*time.Second)
				defer cancel()
				cmd := exec.CommandContext(run, a.projects.config.python, "-I", "-S", "-B", "-c", "import sys; compile(sys.stdin.buffer.read(), '<entry>', 'exec')")
				cmd.Dir = dir
				cmd.Env = []string{"SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}
				cmd.Stdin = strings.NewReader(code)
				e = cmd.Run()
				if e != nil && cmd.ProcessState == nil || run.Err() != nil {
					return nil, ai.ErrQuery
				}
				return ai.Result{"compiled": e == nil, "entry_id": ai.Hash(entry)}, nil
			}
		}
	case "package_upload", "rollback":
		var idle bool
		err := a.db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM pr_scheduled_tasks WHERE (source->>'project_id'=$1 OR source->>'upload_id'=$1) AND (enabled OR status='running')) AND NOT EXISTS(SELECT FROM pr_persistent_tasks WHERE (source->>'project_id'=$1 OR source->>'upload_id'=$1) AND (auto_start OR status<>'stopped')) AND NOT EXISTS(SELECT FROM pr_executions WHERE project_id=$1 AND status IN ('running','pending'))`, p.ID).Scan(&idle)
		if err != nil || !idle {
			return invalid()
		}
		var next project
		var upload archiveUpload
		if s.Name == "package_upload" {
			if u == nil || u.Stream == nil || !strings.HasSuffix(strings.ToLower(u.Name), ".zip") {
				return invalid()
			}
			temp, err := os.MkdirTemp("", "tn-package-*")
			if err != nil {
				return invalid()
			}
			cleanup = func() { _ = os.RemoveAll(temp) }
			upload = archiveUpload{filename: u.Name, temporaryPath: filepath.Join(temp, "upload.zip"), confirmImpact: true}
			dst, e := os.Create(upload.temporaryPath)
			if e != nil {
				cleanup()
				return invalid()
			}
			n, e := io.Copy(dst, u.Stream)
			if dst.Close() != nil || e != nil || n != u.Size {
				cleanup()
				return invalid()
			}
			next.Root = filepath.Join(temp, "source")
			if os.Mkdir(next.Root, 0700) != nil {
				cleanup()
				return invalid()
			}
			next.Metadata, err = extractArchive(ctx, upload.temporaryPath, next.Root)
			next.SourceHash = next.Metadata.SourceHash
		} else {
			next, err = a.previous(ctx, p)
		}
		if err != nil {
			return "", nil, nil, cleanup, ai.ErrQuery
		}
		findings, err := projectFindings(next)
		risk, _ := summarizeFindings(findings)
		impact, ie := a.projects.impact(ctx, p.ID, next.Metadata.EntryCandidates, true)
		if err != nil || risk != "low" || ie != nil || len(impact.Missing) > 0 {
			return "", nil, nil, cleanup, ai.ErrQuery
		}
		diff, e := scriptDiff(next, p)
		if e != nil {
			return "", nil, nil, cleanup, e
		}
		parts = append(parts, next.SourceHash, next.ReleaseID, impact)
		lines = append(lines, "目标源码 "+next.SourceHash, fmt.Sprintf("变更脚本 %d 个，影响停用任务 %d 个，无自动执行", len(diff), len(impact.Tasks)))
		for _, change := range diff[:min(len(diff), 10)] {
			lines = append(lines, fmt.Sprintf("%v · %v → %v", change["name"], change["before"], change["after"]))
		}
		apply = func() (ai.Result, error) {
			var e error
			if u != nil {
				_, e = a.projects.updateLocked(ctx, p.ID, upload)
			} else {
				_, e = a.projects.rollbackLocked(ctx, p.ID, true)
			}
			if e != nil {
				return nil, e
			}
			active, e := a.projects.get(ctx, p.ID)
			if e != nil || active.SourceHash != next.SourceHash {
				return nil, ai.ErrQuery
			}
			return ai.Result{"version_id": active.ReleaseID}, nil
		}
	default:
		return invalid()
	}
	return ai.Hash(parts), lines, apply, cleanup, nil
}

type approvedRun struct{ release, hash, env string }

func (g approvedRun) verify(ctx context.Context, s *projectService, p project, workspace string) error {
	env, e := aiEnvironmentDigest(ctx, s.db, p.ID)
	if e != nil || p.ReleaseID != g.release || env != g.env {
		return ai.ErrQuery
	}
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return e
	}
	defer root.Close()
	meta, e := analyzeSource(root)
	if e != nil || meta.SourceHash != g.hash {
		return ai.ErrQuery
	}
	return nil
}

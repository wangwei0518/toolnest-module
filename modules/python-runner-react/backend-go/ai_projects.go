package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

var projectActions = []ai.Action{
	{Name: "project_get", Scope: "python.projects.read", Effect: "read", Title: "查看项目版本与脚本摘要"},
	{Name: "scripts", Scope: "python.scripts.read", Effect: "read", Title: "分页查看脚本指纹"},
	{Name: "version_diff", Scope: "python.versions.read", Effect: "read", Title: "对比当前与备份脚本摘要"},
	{Name: "environment", Scope: "python.environment.read", Effect: "read", Title: "检查依赖环境状态"},
	{Name: "schedules", Scope: "python.schedules.read", Effect: "read", Title: "查看项目定时任务"},
	{Name: "persistent", Scope: "python.persistent.read", Effect: "read", Title: "查看项目常驻任务"},
	{Name: "execution_logs", Scope: "python.logs.read", Effect: "read", Title: "查看脱敏执行日志与错误类别"},
	{Name: "execution_stop", Scope: "python.executions.stop", Effect: "write", Title: "停止指定执行"},
	{Name: "schedule_create", Scope: "python.schedules.create", Effect: "write", Title: "创建默认停用的定时任务"},
	{Name: "persistent_start", Scope: "python.persistent.start", Effect: "write", Title: "启动已审核的常驻任务"},
	{Name: "persistent_stop", Scope: "python.persistent.stop", Effect: "write", Title: "停止指定常驻任务"},
	{Name: "package_upload", Scope: "python.packages.upload", Effect: "upload", Title: "上传 ZIP 到隔离区并对比脚本，审批后更新项目，禁止自动运行"},
	{Name: "rollback", Scope: "python.versions.rollback", Effect: "write", Title: "回退到上个项目版本"},
	{Name: "check", Scope: "python.projects.check", Effect: "write", Title: "在隔离目录检查脚本语法，不执行上传的脚本"},
}

type projectAI struct {
	*scheduleService
	daemon *persistentService
}

func (s *scheduleService) registerProjectAI(m *http.ServeMux, token string, p *persistentService) {
	a := projectAI{s, p}
	ai.Actions(m, token, projectActions, a.handle)
	ai.RegisterUpload(m, token, "python.packages.upload", func() int64 { return maxArchiveBytes }, a.upload)
}
func (a projectAI) handle(ctx context.Context, r ai.Reader, s ai.Action, q ai.Request) (ai.Result, error) {
	if q.Operation != "receipt" && q.Text("project_id") != q.Target {
		return nil, ai.ErrQuery
	}
	if q.Operation == "read" {
		p, e := a.projects.get(ctx, q.Target)
		if e != nil {
			return nil, e
		}
		return a.read(ctx, p, s, q)
	}
	return a.write(ctx, fmt.Sprint(r.ActorID), s, q, nil)
}
func (a projectAI) upload(ctx context.Context, owner string, u ai.Command) (ai.Result, error) {
	q := ai.Request{Target: u.Target, Operation: u.Operation, Revision: u.Revision, Plan: u.Plan, Invocation: u.Invocation, Deadline: u.Deadline, Input: ai.Result{"project_id": u.Target, "revision": u.Expected, "sha256": u.Digest, "filename": u.Name}}
	for _, spec := range projectActions {
		if spec.Effect == "upload" {
			return a.write(ctx, owner, spec, q, &u)
		}
	}
	return nil, ai.ErrQuery
}
func (a projectAI) write(ctx context.Context, owner string, s ai.Action, q ai.Request, u *ai.Command) (ai.Result, error) {
	identity := ai.Hash([]string{q.Plan, q.Target, owner, s.Scope})
	if q.Operation != "preview" {
		var raw []byte
		err := a.db.QueryRow(ctx, `SELECT result FROM pr_ai_receipts WHERE invocation=$1 AND identity=$2`, q.Invocation, identity).Scan(&raw)
		if err == nil || q.Operation == "receipt" {
			if err != nil || len(raw) == 0 {
				return ai.Result{"status": "unknown"}, nil
			}
			var prior ai.Result
			err = json.Unmarshal(raw, &prior)
			return prior, err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if strings.HasPrefix(s.Name, "persistent_") {
		a.daemon.mu.Lock()
		defer a.daemon.mu.Unlock()
	}
	if s.Name == "package_upload" || s.Name == "rollback" {
		a.projects.mutations.Lock()
		defer a.projects.mutations.Unlock()
	}
	p, err := a.projects.get(ctx, q.Target)
	if err != nil {
		return nil, err
	}
	rev, lines, apply, cleanup, err := a.prepare(ctx, p, s, q, u)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return nil, err
	}
	if q.Operation == "preview" {
		return q.Preview(rev, append([]string{s.Title, "项目 " + p.ID, "版本 " + p.ReleaseID}, lines...)...), nil
	}
	if q.Operation != "execute" || q.Revision != rev || time.Now().Unix() >= q.Deadline {
		return ai.Result{"status": "revision_conflict"}, nil
	}
	// A process crash after claiming is deliberately unknown. Never replay an
	// external side effect when the outcome cannot be reconstructed.
	tag, err := a.db.Exec(ctx, `INSERT INTO pr_ai_receipts(invocation,identity) VALUES($1,$2) ON CONFLICT DO NOTHING`, q.Invocation, identity)
	if err != nil || tag.RowsAffected() != 1 {
		return nil, ai.ErrQuery
	}
	out, err := apply()
	if err != nil {
		return nil, err
	}
	out["status"] = "succeeded"
	_, err = a.db.Exec(ctx, `UPDATE pr_ai_receipts SET result=$2 WHERE invocation=$1`, q.Invocation, out)
	return out, err
}
func projectRevision(p project) string {
	return ai.Hash([]any{p.ID, p.ReleaseID, p.SourceHash, p.RequirementsHash})
}
func (a projectAI) previous(ctx context.Context, p project) (project, error) {
	var old project
	old.ID = p.ID
	err := a.db.QueryRow(ctx, `SELECT id,root_path,source_hash FROM pr_project_releases WHERE project_id=$1 AND id<>$2 ORDER BY created_at DESC LIMIT 1`, p.ID, p.ReleaseID).Scan(&old.ReleaseID, &old.Root, &old.SourceHash)
	if err != nil || a.projects.validateProjectRoot(old) != nil {
		return old, ai.ErrQuery
	}
	root, err := os.OpenRoot(old.Root)
	if err != nil {
		return old, err
	}
	defer root.Close()
	old.Metadata, err = analyzeSource(root)
	if err != nil || old.Metadata.SourceHash != old.SourceHash {
		return old, ai.ErrQuery
	}
	return old, nil
}
func scripts(p project) (map[string]string, error) {
	root, e := os.OpenRoot(p.Root)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	out := map[string]string{}
	for _, name := range p.Metadata.PythonFiles {
		data, e := readProjectScanFile(root, name, maxProjectFileBytes)
		if e != nil {
			return nil, e
		}
		out[name] = ai.Hash(data)
	}
	return out, nil
}
func scriptDiff(current, prior project) ([]ai.Result, error) {
	next, e := scripts(current)
	if e != nil {
		return nil, e
	}
	prev := map[string]string{}
	if prior.Root != "" {
		prev, e = scripts(prior)
		if e != nil {
			return nil, e
		}
	}
	var names []string
	for name, h := range next {
		if h != prev[name] {
			names = append(names, name)
		}
	}
	for name := range prev {
		if next[name] == "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var items []ai.Result
	for _, name := range names {
		items = append(items, ai.Result{"entry_id": ai.Hash(name), "name": name, "before": prev[name], "after": next[name], "candidate": slices.Contains(current.Metadata.EntryCandidates, name)})
	}
	return items, nil
}
func (a projectAI) read(ctx context.Context, p project, s ai.Action, q ai.Request) (ai.Result, error) {
	var items []ai.Result
	var err error
	switch s.Name {
	case "project_get":
		items = []ai.Result{{"project_id": p.ID, "version_id": p.ReleaseID, "source_hash": p.SourceHash, "script_count": len(p.Metadata.PythonFiles), "status": p.Status}}
	case "scripts", "version_diff":
		var old project
		if s.Name == "version_diff" {
			old, err = a.previous(ctx, p)
			if err != nil {
				return nil, err
			}
		}
		items, err = scriptDiff(p, old)
	case "environment":
		var state string
		err = a.db.QueryRow(ctx, `SELECT coalesce((SELECT status FROM pr_environment_states WHERE project_id=$1),'missing')`, p.ID).Scan(&state)
		items = []ai.Result{{"state": state, "requirements_hash": p.RequirementsHash}}
	case "schedules", "persistent":
		table := "pr_scheduled_tasks"
		if s.Name == "persistent" {
			table = "pr_persistent_tasks"
		}
		rows, e := a.db.Query(ctx, `SELECT id,status,source->>'entry_file' FROM `+table+` WHERE source->>'type'='archive' AND coalesce(nullif(source->>'project_id',''),source->>'upload_id')=$1 ORDER BY id LIMIT 26 OFFSET $2`, p.ID, q.Offset())
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var id, state, entry string
			if e = rows.Scan(&id, &state, &entry); e != nil {
				return nil, e
			}
			items = append(items, ai.Result{"task_id": id, "state": state, "entry_id": ai.Hash(entry)})
		}
		out := ai.ActionPage(items, projectRevision(p), 0)
		if len(items) > 25 {
			out["next_cursor"] = fmt.Sprint(q.Offset() + 25)
		}
		return out, rows.Err()
	case "execution_logs":
		task := q.Text("task_id")
		data, e := a.aiRead(ctx, []string{p.ID + "/" + task}, "log_excerpt", aiQuery{Task: task, Project: p.ID, Execution: q.Text("execution_id")})
		if e != nil {
			return nil, e
		}
		items = data["items"].([]ai.Result)
		var stdout, stderr int
		err = a.db.QueryRow(ctx, `SELECT coalesce(octet_length(stdout),0),coalesce(octet_length(stderr),0) FROM pr_executions WHERE id=$1 AND project_id=$2 AND trigger_id=$3`, q.Text("execution_id"), p.ID, task).Scan(&stdout, &stderr)
		items[0]["stdout_bytes"], items[0]["stderr_bytes"] = stdout, stderr
	default:
		return nil, ai.ErrQuery
	}
	return ai.ActionPage(items, projectRevision(p), q.Offset()), err
}

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

type aiQuery struct {
	Task      string `json:"task_id"`
	Project   string `json:"project_id"`
	Execution string `json:"execution_id"`
	Offset    int    `json:"offset"`
}
type aiRun struct {
	Target              string `json:"workflow_id"`
	Operation, Revision string
	Invocation          string `json:"invocation_id"`
	Plan                string `json:"plan_id"`
	Deadline            int64
}

func (s *scheduleService) registerAI(m *http.ServeMux, token string) {
	reads := map[string]ai.Handler{}
	for _, name := range []string{"tasks", "executions", "execution_get", "log_excerpt"} {
		reads[name+"_v1"] = ai.Bind(func(ctx context.Context, r ai.Reader, q aiQuery) (ai.Result, error) {
			return s.aiRead(ctx, r.IDs, name, q)
		})
	}
	ai.RegisterScopes(m, token, map[string]map[string]ai.Handler{"python.read": reads, "python.run": {"run_v1": ai.Bind(s.aiRun)}})
}

func (s *scheduleService) aiRead(ctx context.Context, ids []string, name string, q aiQuery) (ai.Result, error) {
	if q.Offset < 0 || q.Offset > 10000 {
		return nil, ai.ErrQuery
	}
	items := []ai.Result{}
	if name == "tasks" {
		rows, e := s.db.Query(ctx, `SELECT id,coalesce(nullif(source->>'project_id',''),source->>'upload_id'),enabled,status,last_status FROM pr_scheduled_tasks
 WHERE source->>'type'='archive' AND (coalesce(nullif(source->>'project_id',''),source->>'upload_id')||'/'||id)=ANY($1) ORDER BY id LIMIT 25 OFFSET $2`, ids, q.Offset)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var id, p, status string
			var last *string
			var enabled bool
			if e = rows.Scan(&id, &p, &enabled, &status, &last); e != nil {
				return nil, e
			}
			items = append(items, ai.Result{"task_id": id, "project_id": p, "enabled": enabled, "state": status, "last_status": last})
		}
		return ai.Result{"items": items}, rows.Err()
	}
	if !slices.Contains(ids, q.Project+"/"+q.Task) || name != "executions" && q.Execution == "" {
		return nil, ai.ErrQuery
	}
	rows, e := s.db.Query(ctx, `SELECT id,status,started_at,duration_ms,exit_code,
 CASE WHEN status='timeout' THEN 'timeout' WHEN status='failed' THEN
 CASE WHEN position('ModuleNotFoundError:' in stderr)>0 THEN 'missing_dependency'
 WHEN position('SyntaxError:' in stderr)>0 THEN 'syntax_error'
 WHEN position('PermissionError:' in stderr)>0 THEN 'permission_denied' ELSE 'runtime_error' END ELSE '' END
 FROM pr_executions WHERE project_id=$1 AND trigger_id=$2 AND trigger_type='schedule' AND source_type='archive'
 AND ($3='' OR id=$3) ORDER BY started_at DESC,id LIMIT 25 OFFSET $4`, q.Project, q.Task, q.Execution, q.Offset)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var id, status, category string
		var started time.Time
		var duration, code *int64
		if e = rows.Scan(&id, &status, &started, &duration, &code, &category); e != nil {
			return nil, e
		}
		items = append(items, ai.Result{"execution_id": id, "state": status, "started_at": started, "duration_ms": duration, "exit_code": code, "error_category": category})
	}
	if name != "executions" && len(items) != 1 {
		return nil, ai.ErrQuery
	}
	return ai.Result{"items": items}, rows.Err()
}

type aiRunGuard struct {
	updated                                                          time.Time
	execution, invocation, sourceHash, release, project, env, python string
	deadline                                                         int64
}

func aiHash(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func aiEnvironmentDigest(ctx context.Context, db *pgxpool.Pool, id string) (string, error) {
	var raw []byte
	err := db.QueryRow(ctx, `SELECT to_jsonb(e) FROM pr_environment_states e WHERE project_id=$1 AND status='ready'`, id).Scan(&raw)
	return aiHash(raw), err
}

// Validate the actual copy after the regular project scan and before Python starts.
func (g *aiRunGuard) check(ctx context.Context, e *executions, p preparedExecution, workspace string) error {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	m, err := analyzeSource(root)
	if err != nil || m.SourceHash != g.sourceHash || p.interpreter != g.python || p.projectID == nil || *p.projectID != g.project {
		return ai.ErrQuery
	}
	env, err := aiEnvironmentDigest(ctx, e.db, g.project)
	if err != nil || env != g.env || time.Now().Unix() >= g.deadline {
		return ai.ErrQuery
	}
	var active string
	if e.db.QueryRow(ctx, "SELECT active_release_id FROM pr_projects WHERE id=$1", g.project).Scan(&active) != nil || active != g.release {
		return ai.ErrQuery
	}
	return nil
}

func (s *scheduleService) aiRun(ctx context.Context, r ai.Reader, c aiRun) (ai.Result, error) {
	project, id, ok := strings.Cut(c.Target, "/")
	if !ok || !slices.Contains(r.IDs, c.Target) {
		return nil, ai.ErrQuery
	}
	execution := "exec_ai_" + aiHash(c.Invocation)[:32]
	receipt := func() (ai.Result, error) {
		var status string
		err := s.db.QueryRow(ctx, `SELECT status FROM pr_executions WHERE id=$1 AND project_id=$2 AND trigger_id=$3 AND source_config->>'ai_invocation_id'=$4`, execution, project, id, c.Invocation).Scan(&status)
		if err != nil {
			return nil, err
		}
		return ai.Result{"status": "succeeded", "execution_id": execution, "execution_state": status}, nil
	}
	if c.Operation == "receipt" {
		return receipt()
	}
	if c.Operation != "preview" && c.Operation != "execute" {
		return nil, ai.ErrQuery
	}
	var raw []byte
	var updated time.Time
	err := s.db.QueryRow(ctx, `SELECT to_jsonb(s),updated_at FROM pr_scheduled_tasks s WHERE id=$1 AND enabled AND status<>'running'`, id).Scan(&raw, &updated)
	var task schedule
	if err != nil || json.Unmarshal(raw, &task) != nil || task.Source.Type != "archive" || task.Source.EntryFile == "" || task.Source.Code != "" {
		return nil, ai.ErrQuery
	}
	selected := task.Source.ProjectID
	if selected == "" {
		selected = task.Source.UploadID
	}
	policy := normalizeNotification(task.Notification)
	if selected != project || policy.NotifyOnFailure || policy.NotifyOnRecovered || policy.NotifyOnSuccess || policy.ForwardOutputOnSuccess {
		return nil, ai.ErrQuery
	}
	p, err := s.projects.get(ctx, project)
	if err != nil {
		return nil, err
	}
	scan, err := s.projects.loadProjectScan(ctx, p)
	if err != nil || scan.require(task.Source.Security, "AI") != nil || scan.RiskLevel != "low" {
		return nil, ai.ErrQuery
	}
	env, err := aiEnvironmentDigest(ctx, s.db, project)
	if err != nil {
		return nil, err
	}
	python, err := s.projects.resolvePython(ctx, project, "project_venv")
	if err != nil {
		return nil, err
	}
	revision := aiHash([]any{raw, p.ReleaseID, p.SourceHash, scan.ID, env, python})
	if c.Operation == "preview" {
		return ai.Result{"revision": revision, "workflow_id": c.Target, "lines": []string{"运行已有定时任务 · " + task.Name, c.Target, "版本 " + p.ReleaseID, "源码 SHA-256 " + p.SourceHash, "入口 " + task.Source.EntryFile, "参数摘要 " + aiHash(task.Args), "项目环境 " + env, "已通过低风险扫描 · 任务通知关闭", fmt.Sprintf("超时 %g 秒 · 脚本仍可能读写文件或访问网络", task.Timeout)}}, nil
	}
	if c.Invocation == "" || c.Plan == "" || c.Revision != revision || time.Now().Unix() >= c.Deadline {
		return ai.Result{"status": "revision_conflict"}, nil
	}
	guard := &aiRunGuard{updated: updated, execution: execution, invocation: c.Invocation, sourceHash: p.SourceHash, release: p.ReleaseID, project: project, env: env, python: python, deadline: c.Deadline}
	if err = s.dispatchChecked(ctx, task, false, guard); err != nil {
		return nil, err
	}
	return receipt()
}

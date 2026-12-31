package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

func (repo *repository) registerAttachment(m *http.ServeMux, token, dir string) {
	spec := actionSpec{"attach", "workflow.attachments.create", "ticket_node", "上传工单节点附件", true}
	ai.RegisterUpload(m, token, spec.scope, func() int64 { return 2 << 30 }, func(ctx context.Context, owner string, u ai.Command) (ai.Result, error) {
		actor, err := strconv.ParseInt(owner, 10, 64)
		if err != nil {
			return nil, err
		}
		r := ai.Reader{Scope: spec.scope, IDs: []string{u.Target}, ActorID: actor}
		in := actionCall{Target: u.Target, Operation: u.Operation, Revision: u.Revision, Invocation: u.Invocation, Deadline: u.Deadline, Plan: u.Plan}
		if u.Operation == "receipt" {
			return repo.runAction(ctx, spec, r, in)
		}
		if !resourceKey.MatchString(u.Node) || !resourceKey.MatchString(u.Field) || len(u.Expected) != 64 {
			return nil, ai.ErrQuery
		}
		head := make([]byte, 512)
		n, err := io.ReadFull(u.Stream, head)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, err
		}
		in.Input = record{"project_id": u.Target, "ticket_id": u.Ticket, "node_id": u.Node, "field_id": u.Field, "revision": u.Expected, "name": u.Name, "size": u.Size, "sha256": u.Digest, "mime": http.DetectContentType(head[:n])}
		if u.Operation == "preview" {
			return repo.runAction(ctx, spec, r, in)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		if err = root.Mkdir("attachments", 0750); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		id := newID()
		path := filepath.Join("attachments", id)
		dst, err := root.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0640)
		if err != nil {
			return nil, err
		}
		keep := false
		defer func() {
			if !keep {
				_ = root.Remove(path)
			}
		}()
		_, err = dst.Write(head[:n])
		if err == nil {
			_, err = io.CopyN(dst, u.Stream, u.Size-int64(n))
		}
		if closeErr := dst.Close(); err != nil || closeErr != nil {
			return nil, errors.Join(err, closeErr)
		}
		in.attachment = record{"id": id, "stored_name": id, "storage_path": filepath.Join(dir, path), "extension": filepath.Ext(u.Name)}
		out, err := repo.runAction(ctx, spec, r, in)
		keep = err == nil && out["attachment_id"] == id
		return out, err
	})
}

func (s *workflowState) attachAI(c actionCall, ticket record, at string) (string, error) {
	in := c.Input
	nodeID, fieldID := stringValue(in["node_id"]), stringValue(in["field_id"])
	_, node, limit, err := attachmentLimit(s, stringValue(ticket["id"]), nodeID, fieldID)
	if err != nil || numberOrZero(in["size"]) > limit*1024*1024 {
		return "", ai.ErrQuery
	}
	v := s.ticketVersion(ticket)
	def := findRecord(asRecords(v["nodes"]), nodeID)
	hidden := conditionalHiddenFields(ticket, v, node, asRecord(node["values"]))
	field := findRecord(formFieldsForValidation(def, hidden), fieldID)
	if field == nil || field["type"] == "image" && in["mime"] != "image/png" && in["mime"] != "image/jpeg" && in["mime"] != "image/webp" && in["mime"] != "image/gif" {
		return "", ai.ErrQuery
	}
	if c.Operation == "preview" {
		return "", nil
	}
	item := c.attachment
	if item == nil {
		return "", ai.ErrQuery
	}
	item["ticket_id"], item["ticket_node_id"], item["field_id"] = ticket["id"], node["id"], fieldID
	item["filename"], item["mime_type"], item["size"], item["created_at"] = in["name"], in["mime"], in["size"], at
	s.entities["attachments"] = append(s.entities["attachments"], item)
	ticket["updated_at"] = at
	return stringValue(item["id"]), nil
}

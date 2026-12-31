package ai

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Query struct {
	ID, Keyword string
	Offset      int
}
type Command struct {
	Publish                          bool      `json:"-"`
	Ticket, Node, Field              string    `json:"-"`
	Stream                           io.Reader `json:"-"`
	Expected                         string    `json:"expected_revision"`
	Operation, Revision, Title, Mark string
	IDs                              []string
	Target                           string `json:"workflow_id"`
	Invocation                       string `json:"invocation_id"`
	Plan                             string `json:"plan_id"`
	Deadline                         int64
	Ref                              string `json:"file_ref"`
	Name                             string `json:"file_name"`
	Digest                           string `json:"sha256"`
	Data                             []byte
	Size                             int64
	Minutes                          int64  `json:"duration_minutes"`
	Grants                           int64  `json:"max_grants"`
	Transfer                         string `json:"transfer_id"`
	Wallpaper                        string `json:"wallpaper_id"`
	X, Y, Width, Height              float64
}

func (c Command) Preview(lines []string) Result {
	return Result{"workflow_id": c.Target, "revision": fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%q", lines)))), "lines": lines}
}
func (c Command) Check(preview Result) Result {
	if c.Operation == "preview" {
		return preview
	}
	if c.Revision != preview["revision"] {
		return Result{"status": "revision_conflict"}
	}
	if time.Now().Unix() >= c.Deadline {
		return Result{"status": "expired"}
	}
	return nil
}
func Page[T any](items []T, offset int) Result {
	out := Result{"items": []T{}}
	if offset >= 0 && offset < len(items) {
		end := min(offset+25, len(items))
		out["items"] = items[offset:end]
		if end < len(items) {
			out["next_page"] = end
		}
	}
	return out
}

type ReadBusiness func(context.Context, string, string, Query) (Result, error)
type WriteBusiness func(context.Context, string, Command) (Result, error)

func Business(mux *http.ServeMux, token, read, write string, names []string, get ReadBusiness, apply WriteBusiness) {
	owner := func(r Reader) (string, error) {
		id := strconv.FormatInt(r.ActorID, 10)
		target := id
		if read == "anime.read" {
			target = "shared"
		}
		if len(r.IDs) != 1 || r.IDs[0] != target {
			return "", ErrQuery
		}
		return id, nil
	}
	handlers := map[string]Handler{}
	for _, name := range names {
		handlers[name+"_v1"] = Bind(func(ctx context.Context, r Reader, q Query) (Result, error) {
			id, err := owner(r)
			if err != nil || q.Offset < 0 || q.Offset > 1000000 || name != "list" && name != "today" && name != "weekly" && q.ID == "" {
				return nil, ErrQuery
			}
			return get(ctx, id, name, q)
		})
	}
	run := Bind(func(ctx context.Context, r Reader, c Command) (Result, error) {
		id, err := owner(r)
		if err != nil || c.Target != r.IDs[0] {
			return nil, ErrQuery
		}
		switch c.Operation {
		case "receipt", "execute":
			if c.Invocation == "" || c.Plan == "" {
				return nil, ErrQuery
			}
		case "preview":
		default:
			return nil, ErrQuery
		}
		if c.Ref != "" {
			if c.Size < 1 || c.Size > 6<<20 || c.Name == "" || len(c.Digest) != 64 {
				return nil, ErrQuery
			}
			if c.Operation == "execute" || read == "wallpaper.read" {
				if int64(len(c.Data)) != c.Size || fmt.Sprintf("%x", sha256.Sum256(c.Data)) != c.Digest {
					return nil, ErrQuery
				}
			}
		}
		return apply(ctx, id, c)
	})
	RegisterScopes(mux, token, map[string]map[string]Handler{read: handlers, write: {"business_v1": run}})
}

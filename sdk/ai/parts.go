package ai

import (
	"encoding/base64"
	"io"
	"os"
	"strconv"
)

const PartSize int64 = 32768

func (q Request) Number(name string) float64 { n, _ := q.Input[name].(float64); return n }
func (q Request) Personal(r Reader) bool {
	return r.ActorID > 0 && strconv.FormatInt(r.ActorID, 10) == q.Target
}
func (q Request) IDs(limit int) ([]string, error) {
	raw, ok := q.Input["ids"].([]any)
	if !ok || len(raw) < 2 || len(raw) > limit {
		return nil, ErrQuery
	}
	seen := map[string]bool{}
	var ids []string
	for _, v := range raw {
		id, ok := v.(string)
		if !ok || id == "" || seen[id] {
			return nil, ErrQuery
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}
func (q Request) Part(size int64) (int64, int64, error) {
	n, ok := q.Input["part"].(float64)
	if !ok || n < 0 || n > 1000000 || float64(int64(n)) != n || size < 1 {
		return 0, 0, ErrQuery
	}
	start := int64(n) * PartSize
	if start >= size {
		return 0, 0, ErrQuery
	}
	return start, min(size-start, PartSize), nil
}
func (q Request) FilePart(path, name, rev string) (Result, error) {
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	stat, e := file.Stat()
	if e != nil || !stat.Mode().IsRegular() {
		return nil, ErrQuery
	}
	start, n, e := q.Part(stat.Size())
	if e != nil {
		return nil, e
	}
	return q.PartResult(io.NewSectionReader(file, start, n), stat.Size(), name, rev)
}
func (q Request) PartResult(src io.Reader, size int64, name, rev string) (Result, error) {
	start, n, e := q.Part(size)
	if e != nil {
		return nil, e
	}
	data, e := io.ReadAll(io.LimitReader(src, n+1))
	if e != nil || int64(len(data)) != n {
		return nil, ErrQuery
	}
	return ActionPage([]Result{{"name": name, "size": size, "part": start / PartSize, "last": start+n == size, "content_base64": base64.StdEncoding.EncodeToString(data)}}, rev, 0), nil
}

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

var receiptActions = []ai.Action{
	{Name: "history", Scope: "receipt.history.read", Effect: "read", Title: "查看个人小票草稿历史"},
	{Name: "draft_get", Scope: "receipt.drafts.read", Effect: "read", Title: "核对本人小票金额和明细"},
	{Name: "export_png", Scope: "receipt.export", Effect: "write", Title: "渲染个人小票 PNG，金额按分核算，不发送"},
	{Name: "download", Scope: "receipt.export.read", Effect: "read", Title: "分块读取本人已导出的 PNG"},
}

func receiptFont() (font.Face, error) {
	for _, path := range []string{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc", `C:\Windows\Fonts\msyh.ttc`, "/System/Library/Fonts/PingFang.ttc", ""} {
		raw := goregular.TTF
		if path != "" {
			var err error
			raw, err = os.ReadFile(path)
			if err != nil {
				continue
			}
		}
		col, e := opentype.ParseCollection(raw)
		if e != nil {
			continue
		}
		f, e := col.Font(0)
		if e != nil {
			continue
		}
		return opentype.NewFace(f, &opentype.FaceOptions{Size: 21, DPI: 72, Hinting: font.HintingFull})
	}
	return nil, ai.ErrQuery
}
func paintReceipt(d draft) (image.Image, error) {
	face, e := receiptFont()
	if e != nil {
		return nil, e
	}
	defer face.Close()
	width := 640
	img := image.NewRGBA(image.Rect(0, 0, width, 320+len(d.Receipt.Items)*110))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	ink := image.NewUniform(color.Gray{Y: 30})
	pen := font.Drawer{Dst: img, Src: ink, Face: face}
	y := 50
	line := func(label, value string) error {
		for _, r := range label + value {
			if _, ok := face.GlyphAdvance(r); !ok {
				return fmt.Errorf("missing font glyph")
			}
		}
		text := ""
		for _, r := range label {
			if pen.MeasureString(text+string(r)).Ceil() > width-64 {
				pen.Dot = fixed.P(32, y)
				pen.DrawString(text)
				text = ""
				y += 30
			}
			text += string(r)
		}
		pen.Dot = fixed.P(32, y)
		pen.DrawString(text)
		pen.Dot = fixed.P(width-32-pen.MeasureString(value).Ceil(), y)
		pen.DrawString(value)
		y += 33
		return nil
	}
	divider := func() {
		for x := 32; x < width-32; x += 14 {
			draw.Draw(img, image.Rect(x, y-10, x+8, y-8), ink, image.Point{}, draw.Src)
		}
		y += 25
	}
	if e = line(d.Receipt.Shop, ""); e != nil {
		return nil, e
	}
	line("TOOLNEST   /   CNY", d.Date)
	divider()
	for _, v := range d.Receipt.Items {
		if e = line(v.Name, ""); e != nil {
			return nil, e
		}
		line(fmt.Sprintf("%d x %s", v.Quantity, money(v.Price)), money(v.Price*v.Quantity))
	}
	divider()
	line("TOTAL", money(d.Total))
	return img.SubImage(image.Rect(0, 0, width, y+20)), nil
}
func getDraft(dir, id string) (draft, error) {
	var d draft
	if !draftID.MatchString(id) {
		return d, ai.ErrQuery
	}
	raw, e := os.ReadFile(filepath.Join(dir, id+".json"))
	if e != nil || json.Unmarshal(raw, &d) != nil {
		return d, ai.ErrQuery
	}
	checked, e := d.Receipt.validate()
	if e != nil || checked["total_fen"] != d.Total {
		return d, ai.ErrQuery
	}
	return d, nil
}
func registerExports(m *http.ServeMux, token, dir string) {
	ai.Actions(m, token, receiptActions, func(ctx context.Context, r ai.Reader, s ai.Action, q ai.Request) (ai.Result, error) {
		if !q.Personal(r) || dir == "" {
			return nil, ai.ErrQuery
		}
		folder := filepath.Join(dir, "drafts", q.Target)
		exports := filepath.Join(dir, "exports", q.Target)
		if s.Name == "history" {
			entries, e := os.ReadDir(folder)
			if e != nil && !os.IsNotExist(e) {
				return nil, e
			}
			var rows []ai.Result
			for _, f := range entries {
				id := f.Name()[:max(0, len(f.Name())-5)]
				if f.Name() != id+".json" {
					continue
				}
				d, e := getDraft(folder, id)
				if e != nil {
					continue
				}
				rows = append(rows, ai.Result{"draft_id": id, "shop": d.Receipt.Shop, "date": d.Date, "total_fen": d.Total})
			}
			slices.SortStableFunc(rows, func(a, b ai.Result) int {
				if a["date"].(string) > b["date"].(string) {
					return -1
				}
				if a["date"] == b["date"] {
					return 0
				}
				return 1
			})
			return ai.ActionPage(rows, ai.Hash(rows), q.Offset()), nil
		}
		if s.Name == "download" {
			id := q.Text("export_id")
			if !draftID.MatchString(id) {
				return nil, ai.ErrQuery
			}
			return q.FilePart(filepath.Join(exports, id+".png"), "receipt.png", id)
		}
		id := ai.Hash([]string{q.Target, q.Plan, q.Invocation})
		dest := filepath.Join(exports, id+".png")
		out := ai.Result{"status": "succeeded", "export_id": id, "printed": false}
		if q.Operation == "receipt" {
			_, e := os.Stat(dest)
			return out, e
		}
		d, e := getDraft(folder, q.Text("draft_id"))
		if e != nil {
			return nil, e
		}
		rev := ai.Hash(d)
		if s.Name == "draft_get" {
			return ai.ActionPage([]ai.Result{{"receipt": d.Receipt, "date": d.Date, "total_fen": d.Total}}, rev, 0), nil
		}
		if q.Operation == "preview" {
			return q.Preview(rev, "导出个人 PNG · "+d.Receipt.Shop, "合计 "+money(d.Total), "不打印，不外发"), nil
		}
		if q.Revision != rev {
			return ai.Result{"status": "revision_conflict"}, nil
		}
		img, e := paintReceipt(d)
		if e != nil {
			return nil, e
		}
		if e = os.MkdirAll(exports, 0700); e != nil {
			return nil, e
		}
		f, e := os.CreateTemp(exports, ".png-*")
		if e != nil {
			return nil, e
		}
		defer os.Remove(f.Name())
		e = png.Encode(f, img)
		if closeErr := f.Close(); e != nil || closeErr != nil || ctx.Err() != nil || time.Now().Unix() >= q.Deadline {
			return nil, ai.ErrQuery
		}
		if e = os.Link(f.Name(), dest); e != nil && !os.IsExist(e) {
			return nil, e
		}
		return out, nil
	})
}

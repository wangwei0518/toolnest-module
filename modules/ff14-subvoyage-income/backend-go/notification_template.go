package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type noticeKind string

const (
	incomeNotice noticeKind = "income"
	returnNotice noticeKind = "return"
	noticeLimit             = 4000
)

type noticeTemplate struct {
	Enabled bool   `json:"enabled"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}

type noticeSettings struct {
	Income       noticeTemplate `json:"income"`
	Return       noticeTemplate `json:"return"`
	MergeMinutes int            `json:"mergeMinutes"`
}

func defaultNoticeSettings() noticeSettings {
	return noticeSettings{
		Income: noticeTemplate{Title: "{{companyName}} · 潜水艇收益更新",
			Body: "**{{date}} 累计 NPC 估值** · {{totalGil}} Gil\n\n较上次快照 **{{deltaGil}} Gil**\n\n{{itemsSummary}}"},
		Return: noticeTemplate{Title: "{{companyName}} · {{vesselCount}} 艘潜水艇预计已返航",
			Body: "**预计已返航（北京时间）**\n\n{{vesselList}}"},
		MergeMinutes: 15,
	}
}

func (s noticeSettings) template(kind noticeKind) noticeTemplate {
	if kind == incomeNotice {
		return s.Income
	}
	return s.Return
}

type noticeValues map[string]string

type renderedNotice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

var noticeVariable = regexp.MustCompile(`\{\{([^{}\n]*)\}\}`)
var markdownPunctuation = strings.NewReplacer(
	"\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "{", "\\{", "}", "\\}",
	"[", "\\[", "]", "\\]", "(", "\\(", ")", "\\)", "<", "\\<", ">", "\\>",
	"#", "\\#", "+", "\\+", "-", "\\-", ".", "\\.", "!", "\\!", "|", "\\|",
	"~", "\\~", "&", "\\&", ":", "\\:", "@", "\\@", "/", "\\/",
)

func renderNoticeText(text string, values noticeValues, body bool) (string, error) {
	var invalid string
	output := noticeVariable.ReplaceAllStringFunc(text, func(token string) string {
		key := token[2 : len(token)-2]
		value, ok := values[key]
		if !ok || (!body && (key == "itemsSummary" || key == "vesselList")) {
			if invalid == "" {
				invalid = token
			}
			return ""
		}
		if body && (key == "companyName" || key == "companyWorld") {
			return markdownPunctuation.Replace(value)
		}
		return value
	})
	if invalid != "" {
		return "", fmt.Errorf("此处不支持占位符 %s", invalid)
	}
	remainder := noticeVariable.ReplaceAllString(text, "")
	if strings.Contains(remainder, "{{") || strings.Contains(remainder, "}}") {
		return "", errors.New("占位符格式错误，请使用 {{变量名}}")
	}
	return strings.TrimSpace(output), nil
}

func renderNotice(t noticeTemplate, values noticeValues) (renderedNotice, error) {
	title, err := renderNoticeText(t.Title, values, false)
	if err != nil {
		return renderedNotice{}, err
	}
	if title == "" || strings.ContainsAny(title, "\r\n") {
		return renderedNotice{}, errors.New("通知标题必须是非空的单行文本")
	}
	body, err := renderNoticeText(t.Body, values, true)
	if err != nil {
		return renderedNotice{}, err
	}
	if utf8.RuneCountInString(title) > noticeLimit || utf8.RuneCountInString(body) > noticeLimit {
		return renderedNotice{}, errors.New("渲染后的通知标题和正文分别最多 4000 字符")
	}
	return renderedNotice{Title: title, Body: body}, nil
}

func (s noticeSettings) validate() error {
	if s.MergeMinutes < 0 || s.MergeMinutes > 60 {
		return errors.New("合并窗口必须为 0–60 分钟")
	}
	for _, kind := range []noticeKind{incomeNotice, returnNotice} {
		if _, err := renderNotice(s.template(kind), sampleNotice(kind)); err != nil {
			return err
		}
	}
	return nil
}

func noticeCompany(id, alias string, p profile) noticeValues {
	name, world := strings.TrimSpace(alias), "—"
	if name == "" && p.Name != nil {
		name = strings.TrimSpace(*p.Name)
	}
	if name == "" {
		name = "部队 #" + id
	}
	if p.World != nil && strings.TrimSpace(*p.World) != "" {
		world = strings.TrimSpace(*p.World)
	}
	return noticeValues{"companyName": name, "companyId": id, "companyWorld": world}
}

func formatNoticeGil(value int64) string {
	digits := strconv.FormatInt(value, 10)
	start := 0
	if digits[0] == '-' {
		start = 1
	}
	for i := len(digits) - 3; i > start; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

type lootValue struct {
	quantity int64
	priced   bool
	price    int64
}

func lootValues(items []item) map[uint32]lootValue {
	values := make(map[uint32]lootValue, len(items))
	for _, row := range items {
		value := lootValue{quantity: row.Quantity}
		if row.Price != nil {
			value.priced = true
			value.price = *row.Price
		}
		values[row.ID] = value
	}
	return values
}

func incomeNoticeChanged(current snapshot, previous *snapshot) bool {
	if previous == nil {
		return len(current.Items) > 0
	}
	return current.Total != previous.Total || !maps.Equal(lootValues(current.Items), lootValues(previous.Items))
}

func putIncomeValues(values noticeValues, report snapshot, previousTotal *int64) noticeValues {
	items := slices.Clone(report.Items)
	slices.SortFunc(items, func(a, b item) int {
		switch {
		case a.Subtotal != nil && b.Subtotal != nil && *a.Subtotal != *b.Subtotal:
			return cmp.Compare(*b.Subtotal, *a.Subtotal)
		case a.Subtotal != nil && b.Subtotal == nil:
			return -1
		case a.Subtotal == nil && b.Subtotal != nil:
			return 1
		default:
			return cmp.Compare(a.ID, b.ID)
		}
	})
	lines := make([]string, 0, 11)
	for _, row := range items[:min(10, len(items))] {
		price := "待估价"
		if row.Subtotal != nil {
			price = formatNoticeGil(*row.Subtotal) + " Gil"
		}
		name := row.Name
		if runes := []rune(name); len(runes) > 120 {
			name = string(runes[:120]) + "…"
		}
		lines = append(lines, fmt.Sprintf("- %s × %s · %s", markdownPunctuation.Replace(name), formatNoticeGil(row.Quantity), price))
	}
	if len(items) > 10 {
		lines = append(lines, fmt.Sprintf("- 另有 %d 种道具", len(items)-10))
	}
	if len(lines) == 0 {
		lines = append(lines, "暂无战利品")
	}
	delta := "—"
	if previousTotal != nil {
		change := report.Total - *previousTotal
		delta = formatNoticeGil(change)
		if change > 0 {
			delta = "+" + delta
		}
	}
	values["date"], values["totalGil"], values["deltaGil"], values["itemsSummary"] =
		report.Date, formatNoticeGil(report.Total), delta, strings.Join(lines, "\n")
	return values
}

type scheduledVessel struct {
	slot int
	due  int64
	name string
}

func returnTime(timestamp int64) string {
	return time.Unix(timestamp, 0).In(beijing).Format("2006-01-02 15:04")
}

func putReturnValues(values noticeValues, vessels []scheduledVessel) noticeValues {
	lines := make([]string, 0, len(vessels))
	for _, v := range vessels {
		name := strings.TrimSpace(v.name)
		if name == "" {
			name = fmt.Sprintf("潜水艇 %d 号", v.slot)
		}
		lines = append(lines, fmt.Sprintf("- %s · %s", markdownPunctuation.Replace(name), returnTime(v.due)))
	}
	values["vesselCount"], values["vesselList"] = strconv.Itoa(len(vessels)), strings.Join(lines, "\n")
	values["firstReturnAt"], values["lastReturnAt"] = returnTime(vessels[0].due), returnTime(vessels[len(vessels)-1].due)
	return values
}

func sampleNotice(kind noticeKind) noticeValues {
	name, world := "示例部队", "示例服务器"
	values := noticeCompany("123456789", "", profile{Name: &name, World: &world})
	if kind == incomeNotice {
		price, subtotal, previousTotal := int64(2000), int64(6000), int64(2000)
		return putIncomeValues(values, snapshot{Date: "2026-11-26", Total: 6000,
			Items: []item{{ID: 1, Name: "示例战利品", Quantity: 3, Price: &price, Subtotal: &subtotal}}}, &previousTotal)
	}
	first := time.Date(2026, 11, 26, 14, 0, 0, 0, beijing).Unix()
	return putReturnValues(values, []scheduledVessel{{slot: 1, due: first, name: "苍蓝号"}, {slot: 2, due: first + 600, name: "深渊号"}})
}

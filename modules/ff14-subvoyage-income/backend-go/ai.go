package main

import (
	"net/http"

	"context"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/url"
	"slices"
	"strconv"
	"time"
)

var aiBeijing = time.FixedZone("UTC+8", 8*3600)

func validCompanyID(id string) bool {
	v, err := strconv.ParseUint(id, 10, 64)
	return err == nil && v > 0 && strconv.FormatUint(v, 10) == id
}
func (r aiReader) company(id string) bool {
	return validCompanyID(id) && slices.Contains(r.IDs, id)
}

type voyageRange struct {
	From string `json:"from" jsonschema:"北京时间 YYYY-MM-DD，含当天"`
	To   string `json:"to" jsonschema:"北京时间 YYYY-MM-DD，含当天"`
}

func (p voyageRange) days(today string) int {
	start, err := time.Parse(time.DateOnly, p.From)
	end, e := time.Parse(time.DateOnly, p.To)
	if err != nil || e != nil || start.Year() < 2010 || p.To > today || end.Before(start) || end.Sub(start) > 365*24*time.Hour {
		return 0
	}
	return int(end.Sub(start)/(24*time.Hour)) + 1
}

type voyagePoint struct {
	Date  string `json:"date"`
	Total *int64 `json:"totalGil"`
}
type voyageSummary struct {
	From       string   `json:"from"`
	To         string   `json:"to"`
	Days       int      `json:"days"`
	Reported   int      `json:"reported_days"`
	Missing    []string `json:"missing_dates"`
	Total      int64    `json:"known_total_gil"`
	Average    *float64 `json:"average_reported_gil"`
	PartialDay string   `json:"unfinished_date,omitempty"`
	Complete   bool     `json:"complete"`
}

func summarizeVoyage(p voyageRange, today string, points []voyagePoint) (voyageSummary, error) {
	s := voyageSummary{From: p.From, To: p.To, Days: p.days(today), Missing: []string{}}
	if s.Days == 0 || points == nil {
		return s, errAIQuery
	}
	values := map[string]int64{}
	for _, v := range points {
		if _, seen := values[v.Date]; seen || v.Date < p.From || v.Date > p.To || v.Total == nil || *v.Total < 0 || *v.Total > 24000000000000 {
			return s, errAIQuery
		}
		values[v.Date] = *v.Total
	}
	date, _ := time.Parse(time.DateOnly, p.From)
	for i := 0; i < s.Days; i++ {
		day := date.AddDate(0, 0, i).Format(time.DateOnly)
		if total, ok := values[day]; ok {
			s.Total += total
			s.Reported++
		} else {
			s.Missing = append(s.Missing, day)
		}
	}
	if s.Reported != len(points) {
		return s, errAIQuery
	}
	if s.Reported > 0 {
		average := float64(s.Total) / float64(s.Reported)
		s.Average = &average
	}
	if p.To == today {
		s.PartialDay = today
	}
	s.Complete = s.Reported == s.Days && s.PartialDay == ""
	return s, nil
}

func (r aiReader) series(ctx context.Context, id string, p voyageRange, today string) (voyageSummary, []voyagePoint, error) {
	if !r.company(id) || p.days(today) == 0 {
		return voyageSummary{}, nil, errAIQuery
	}
	var points []voyagePoint
	if err := r.Get(ctx, "/trend", url.Values{"companyId": {id}, "from": {p.From}, "to": {p.To}}, &points); err != nil {
		return voyageSummary{}, nil, err
	}
	s, err := summarizeVoyage(p, today, points)
	return s, points, err
}

type aiTrendInput struct {
	ID   string `json:"company_id"`
	From string `json:"from"`
	To   string `json:"to"`
}

func (r aiReader) trend(ctx context.Context, in aiTrendInput) (aiResult, error) {
	today := time.Now().In(aiBeijing).Format(time.DateOnly)
	s, points, err := r.series(ctx, in.ID, voyageRange{in.From, in.To}, today)
	if err != nil {
		return nil, err
	}
	return aiResult{"company_id": in.ID, "timezone": "UTC+8", "summary": s, "points": points}, nil
}

type aiComparisonInput struct {
	ID       string      `json:"company_id"`
	Previous voyageRange `json:"previous"`
	Current  voyageRange `json:"current"`
}

func (r aiReader) compare(ctx context.Context, in aiComparisonInput) (aiResult, error) {
	today := time.Now().In(aiBeijing).Format(time.DateOnly)
	if in.Previous.To >= in.Current.From || in.Previous.days(today) != in.Current.days(today) {
		return nil, errAIQuery
	}
	before, _, err := r.series(ctx, in.ID, in.Previous, today)
	if err != nil {
		return nil, err
	}
	after, _, err := r.series(ctx, in.ID, in.Current, today)
	if err != nil {
		return nil, err
	}
	out := aiResult{"company_id": in.ID, "timezone": "UTC+8", "previous": before, "current": after, "comparable": before.Complete && after.Complete}
	if before.Complete && after.Complete {
		diff := after.Total - before.Total
		out["delta_gil"] = diff
		if before.Total > 0 {
			out["change_percent"] = float64(diff) * 100 / float64(before.Total)
		} else {
			out["warning"] = "前期收益为零，无法计算变化百分比。"
		}
	} else {
		out["warning"] = "存在缺报或尚未结束的日期，只展示已知收益，不能推断实际变化。"
	}
	return out, nil
}

type aiReportInput struct {
	ID   string `json:"company_id"`
	Date string `json:"date"`
}

func (r aiReader) report(ctx context.Context, in aiReportInput) (aiResult, error) {
	if !r.company(in.ID) || (voyageRange{in.Date, in.Date}).days(time.Now().In(aiBeijing).Format(time.DateOnly)) != 1 {
		return nil, errAIQuery
	}
	var data struct {
		ID string `json:"companyId"`
		voyagePoint
		Items []struct {
			Price *int64 `json:"npcUnitPriceGil"`
		}
		Generated time.Time `json:"generatedAt"`
	}
	if err := r.Get(ctx, "/reports/"+in.Date, url.Values{"companyId": {in.ID}}, &data); err != nil || data.ID != in.ID || data.Date != in.Date || data.Total == nil {
		return nil, errAIQuery
	}
	unknown := 0
	for _, item := range data.Items {
		if item.Price == nil {
			unknown++
		}
	}
	return aiResult{"company_id": in.ID, "date": in.Date, "total_gil": *data.Total, "generated_at": data.Generated, "item_types": len(data.Items), "unpriced_types": unknown}, nil
}

type aiDashboardInput struct {
	ID    string `json:"company_id"`
	Month string `json:"month" jsonschema:"北京时间 YYYY-MM"`
}

func (r aiReader) dashboard(ctx context.Context, in aiDashboardInput) (aiResult, error) {
	today := time.Now().In(aiBeijing).Format(time.DateOnly)
	month, err := time.Parse("2006-01", in.Month)
	if !r.company(in.ID) || err != nil || month.Year() < 2010 || in.Month > today[:7] {
		return nil, errAIQuery
	}
	var data struct {
		Company struct {
			ID string `json:"companyId"`
		}
		Month   string
		Current *voyagePoint `json:"currentIncome"`
		Trend   []voyagePoint
	}
	if err := r.Get(ctx, "/dashboard", url.Values{"companyId": {in.ID}, "month": {in.Month}}, &data); err != nil || data.Company.ID != in.ID || data.Month != in.Month || data.Trend == nil {
		return nil, errAIQuery
	}
	// The dashboard contains a trailing 90-day trend, including earlier months.
	p := voyageRange{in.Month + "-01", min(today, month.AddDate(0, 1, -1).Format(time.DateOnly))}
	selected := slices.DeleteFunc(data.Trend, func(v voyagePoint) bool { return v.Date < p.From || v.Date > p.To })
	s, err := summarizeVoyage(p, today, selected)
	if err != nil {
		return nil, err
	}
	return aiResult{"company_id": in.ID, "timezone": "UTC+8", "month": in.Month, "summary": s, "latest_across_months": data.Current}, nil
}

type aiResult = ai.Result
type aiReader struct{ ai.Reader }

var errAIQuery = ai.ErrQuery

func registerAI(mux *http.ServeMux, token string) {
	ai.Register(mux, token, "subvoyage.read", map[string]ai.Handler{
		"companies_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args struct{}) (ai.Result, error) {
			return (aiReader{r}).list(ctx, args)
		}),
		"dashboard_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiDashboardInput) (ai.Result, error) {
			return (aiReader{r}).dashboard(ctx, args)
		}),
		"trend_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiTrendInput) (ai.Result, error) {
			return (aiReader{r}).trend(ctx, args)
		}),
		"report_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiReportInput) (ai.Result, error) {
			return (aiReader{r}).report(ctx, args)
		}),
		"compare_periods_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiComparisonInput) (ai.Result, error) {
			return (aiReader{r}).compare(ctx, args)
		}),
	})
}
func (r aiReader) list(ctx context.Context, _ struct{}) (aiResult, error) {
	type option struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	items := []option{}
	var companies []struct {
		ID    string `json:"companyId"`
		Alias string
		Name  string `json:"companyName"`
	}
	if err := r.Get(ctx, "/companies", nil, &companies); err != nil {
		return nil, err
	}
	for _, c := range companies {
		if r.company(c.ID) {
			name := c.Alias
			if name == "" {
				name = c.Name
			}
			items = append(items, option{c.ID, name})
		}
	}
	return aiResult{"items": items}, nil
}

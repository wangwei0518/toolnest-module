package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Notification rows share the report database so a committed snapshot and its pending work recover together.
const noticeSchema = `
CREATE TABLE IF NOT EXISTS ai_notice_receipts (invocation TEXT PRIMARY KEY, identity TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS notification_settings (
 id INTEGER PRIMARY KEY CHECK(id=1), settings BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS notification_voyages (
 company TEXT NOT NULL, slot INTEGER NOT NULL, due INTEGER NOT NULL, name TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'pending', PRIMARY KEY(company,slot,due)
);
CREATE INDEX IF NOT EXISTS notification_voyages_pending ON notification_voyages(state,company,due,slot);
CREATE TABLE IF NOT EXISTS notification_outbox (
 id TEXT PRIMARY KEY, kind TEXT NOT NULL, values_json BLOB NOT NULL,
 state TEXT NOT NULL DEFAULT 'pending', detail TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS notification_outbox_state ON notification_outbox(state);
`

type noticeQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readNoticeSettings(ctx context.Context, db noticeQuery) (noticeSettings, error) {
	settings, err := readJSON[noticeSettings](db.QueryRowContext(ctx, "SELECT settings FROM notification_settings WHERE id=1"))
	if err != nil {
		return noticeSettings{}, err
	}
	if settings == nil {
		return defaultNoticeSettings(), nil
	}
	return *settings, nil
}

func (s *store) updateNoticeSettings(ctx context.Context, next noticeSettings, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = writeNoticeSettings(ctx, tx, next, now); err != nil {
		return err
	}
	return tx.Commit()
}
func writeNoticeSettings(ctx context.Context, tx *sql.Tx, next noticeSettings, now time.Time) error {
	before, err := readNoticeSettings(ctx, tx)
	if err != nil {
		return err
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO notification_settings(id,settings) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET settings=excluded.settings", data); err != nil {
		return err
	}
	for _, kind := range []noticeKind{incomeNotice, returnNotice} {
		if !next.template(kind).Enabled {
			if _, err = tx.ExecContext(ctx, "UPDATE notification_outbox SET state='cancelled' WHERE kind=? AND state='pending'", kind); err != nil {
				return err
			}
		}
	}
	if !next.Return.Enabled {
		if _, err = tx.ExecContext(ctx, "DELETE FROM notification_voyages WHERE state='pending'"); err != nil {
			return err
		}
	} else if !before.Return.Enabled {
		if err = seedNoticeVoyages(ctx, tx, now); err != nil {
			return err
		}
	}
	return nil
}

func seedNoticeVoyages(ctx context.Context, tx *sql.Tx, now time.Time) error {
	rows, err := tx.QueryContext(ctx, "SELECT company,payload FROM fleets")
	if err != nil {
		return err
	}
	defer rows.Close()
	fleets := make(map[string]fleet)
	for rows.Next() {
		var id string
		var raw []byte
		var current fleet
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &current); err != nil {
			return err
		}
		fleets[id] = current
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for id, current := range fleets {
		if err = reconcileNoticeVoyages(ctx, tx, id, current.Vessels, now); err != nil {
			return err
		}
	}
	return nil
}

func reconcileNoticeVoyages(ctx context.Context, tx *sql.Tx, id string, vessels []vessel, now time.Time) error {
	bySlot := make(map[int]vessel, len(vessels))
	for _, v := range vessels {
		bySlot[v.Slot] = v
	}
	for slot := 1; slot <= 4; slot++ {
		v := bySlot[slot]
		var due int64
		if v.Next != nil {
			due = *v.Next
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM notification_voyages WHERE company=? AND slot=? AND due<>? AND state='pending'", id, slot, due); err != nil {
			return err
		}
		if due == 0 {
			continue
		}
		// A previously scheduled voyage stays eligible after its ETA, but an old timestamp in a new snapshot cannot create one.
		if due <= now.Unix() {
			if _, err := tx.ExecContext(ctx, "UPDATE notification_voyages SET name=? WHERE company=? AND slot=? AND due=? AND state='pending'", v.Name, id, slot, due); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notification_voyages(company,slot,due,name) VALUES(?,?,?,?)
ON CONFLICT(company,slot,due) DO UPDATE SET name=excluded.name WHERE state='pending'`, id, slot, due, v.Name); err != nil {
			return err
		}
	}
	return nil
}

func enqueueNotice(ctx context.Context, tx *sql.Tx, id string, kind noticeKind, values noticeValues) error {
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO notification_outbox(id,kind,values_json) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING", id, kind, raw)
	return err
}

func enqueueIncomeNotice(ctx context.Context, tx *sql.Tx, report snapshot, prior []byte) error {
	var previous *snapshot
	if len(prior) > 0 {
		previous = new(snapshot)
		if err := json.Unmarshal(prior, previous); err != nil {
			return err
		}
	}
	if !incomeNoticeChanged(report, previous) {
		return nil
	}
	var baseline *int64
	if previous != nil {
		baseline = &previous.Total
	} else {
		var err error
		baseline, err = priorIncomeTotal(ctx, tx, report.CompanyID, report.Date)
		if err != nil {
			return err
		}
	}
	var alias string
	if err := tx.QueryRowContext(ctx, "SELECT alias FROM companies WHERE id=?", report.CompanyID).Scan(&alias); err != nil {
		return err
	}
	values := putIncomeValues(noticeCompany(report.CompanyID, alias, report.profile), report, baseline)
	id := "income:" + report.CompanyID + ":" + report.Date + ":" + timeKey(report.GeneratedAt)
	return enqueueNotice(ctx, tx, id, incomeNotice, values)
}

func returnNoticeID(company string, group []scheduledVessel) string {
	var key strings.Builder
	key.WriteString(company)
	for _, v := range group {
		fmt.Fprintf(&key, "/%d/%d", v.slot, v.due)
	}
	return fmt.Sprintf("return:%x", sha256.Sum256([]byte(key.String())))
}

func dueNoticeVoyages(ctx context.Context, tx *sql.Tx, now int64, minutes int) error {
	rows, err := tx.QueryContext(ctx, `SELECT company,slot,due,name FROM notification_voyages
WHERE state='pending' AND due<=? ORDER BY company,due,slot`, now)
	if err != nil {
		return err
	}
	defer rows.Close()
	groups := make(map[string][]scheduledVessel)
	var companies []string
	for rows.Next() {
		var id string
		var v scheduledVessel
		if err = rows.Scan(&id, &v.slot, &v.due, &v.name); err != nil {
			return err
		}
		if groups[id] == nil {
			companies = append(companies, id)
		}
		groups[id] = append(groups[id], v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	window := int64(minutes) * 60
	for _, id := range companies {
		for remaining := groups[id]; len(remaining) > 0; {
			due := remaining[0].due + window
			if due > now {
				break
			}
			count := 1
			for window > 0 && count < len(remaining) && remaining[count].due <= due {
				count++
			}
			group := remaining[:count]
			state := "expired"
			if now-due <= int64((24*time.Hour)/time.Second) {
				values, err := returnCompanyValues(ctx, tx, id)
				if err != nil {
					return err
				}
				if err = enqueueNotice(ctx, tx, returnNoticeID(id, group), returnNotice, putReturnValues(values, group)); err != nil {
					return err
				}
				state = "queued"
			}
			for _, v := range group {
				if _, err = tx.ExecContext(ctx, "UPDATE notification_voyages SET state=? WHERE company=? AND slot=? AND due=?", state, id, v.slot, v.due); err != nil {
					return err
				}
			}
			remaining = remaining[count:]
		}
	}
	return nil
}

func returnCompanyValues(ctx context.Context, tx *sql.Tx, id string) (noticeValues, error) {
	var alias string
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT alias,(SELECT payload FROM daily WHERE company=companies.id ORDER BY generated DESC LIMIT 1)
FROM companies WHERE id=?`, id).Scan(&alias, &raw)
	if err != nil {
		return nil, err
	}
	var report snapshot
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &report); err != nil {
			return nil, err
		}
	}
	return noticeCompany(id, alias, report.profile), nil
}

type noticeJob struct {
	id          string
	kind        noticeKind
	message     renderedNotice
	renderError error
}

func (s *store) claimNotice(ctx context.Context, now time.Time) (*noticeJob, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	settings, err := readNoticeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if settings.Return.Enabled {
		if err = dueNoticeVoyages(ctx, tx, now.Unix(), settings.MergeMinutes); err != nil {
			return nil, err
		}
	}
	var job noticeJob
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT id,kind,values_json FROM notification_outbox WHERE state='pending' ORDER BY rowid LIMIT 1").Scan(&job.id, &job.kind, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, tx.Commit()
	}
	if err != nil {
		return nil, err
	}
	var values noticeValues
	if job.renderError = json.Unmarshal(raw, &values); job.renderError == nil {
		job.message, job.renderError = renderNotice(settings.template(job.kind), values)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE notification_outbox SET state='sending' WHERE id=?", job.id); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *store) finishNotice(ctx context.Context, id, state, detail string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE notification_outbox SET state=?,detail=? WHERE id=? AND state='sending'", state, detail, id)
	return err
}

func (s *store) recoverNotices(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "UPDATE notification_outbox SET state='unknown',detail='模块重启时未收到投递结果' WHERE state='sending'")
	return err
}

package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// The former version of the app kept its state in the same file, one table
// per list (projects, tasks…) with one JSON row per element, plus a meta
// table. On the first start of this version, its tables are renamed
// legacy_*, the new schema is created, and what still makes sense is
// carried over: projects (date, hours left), tasks as steps in their order
// (done ones kept for the week), links between projects, recurrences and
// their completions, and the master password. Hours per task become one
// value per project (what a step is worth); axes, the profile, the
// planner's conversations and the hours per day are dropped. A copy of the
// former file is kept next to it (<db>.v1-backup).

var legacyLists = []string{"groups", "projects", "tasks", "recurrences", "completions", "corrections", "lessons", "dismissed",
	"done_log", "usage", "templates", "periods", "runs", "reminders", "waiting", "decisions", "remarks", "agents"}

// prepareLegacy renames the former tables before the new schema is created.
func prepareLegacy(path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil // a new database
	}
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer conn.Close()
	meta, err := exists(conn, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'meta'`)
	if err != nil || !meta {
		return err
	}
	if err := copyFile(path, path+".v1-backup"); err != nil {
		return fmt.Errorf("keep a copy: %w", err)
	}
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range append([]string{"meta"}, legacyLists...) {
		ok, err := exists(tx, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`, t)
		if err != nil {
			return err
		}
		if ok {
			if _, err := tx.Exec(fmt.Sprintf(`ALTER TABLE %q RENAME TO %q`, t, "legacy_"+t)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func copyFile(from, to string) error {
	if _, err := os.Stat(to); err == nil {
		return nil // already kept
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type legacyProject struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Deadline string  `json:"deadline"`
	Free     bool    `json:"free"`
	Rest     float64 `json:"rest"`
	Note     string  `json:"note"`
	Archived bool    `json:"archived"`
}

type legacyTask struct {
	ID        int64   `json:"id"`
	ProjectID int64   `json:"project_id"`
	Title     string  `json:"title"`
	Weight    float64 `json:"weight"`
	Order     int     `json:"order"`
	Prereqs   []int64 `json:"prereqs"`
	Deadline  string  `json:"deadline"`
	Done      string  `json:"done"`
	Note      string  `json:"note"`
}

type legacyRecurrence struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	PerWeek int    `json:"per_week"`
	Days    []int  `json:"days"`
}

type legacyCompletion struct {
	RecurrenceID int64  `json:"recurrence_id"`
	Day          string `json:"day"`
}

func legacyRows[T any](q querier, table string) ([]T, error) {
	ok, err := exists(q, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`, "legacy_"+table)
	if err != nil || !ok {
		return nil, err
	}
	rows, err := q.Query(fmt.Sprintf(`SELECT data FROM %q ORDER BY pos`, "legacy_"+table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var v T
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return nil, fmt.Errorf("%s: %w", table, err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// importLegacy carries the renamed tables over, then drops them.
func (s *Store) importLegacy() error {
	ok, err := exists(s.db, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'legacy_meta'`)
	if err != nil || !ok {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		projects, err := legacyRows[legacyProject](tx, "projects")
		if err != nil {
			return err
		}
		tasks, err := legacyRows[legacyTask](tx, "tasks")
		if err != nil {
			return err
		}
		recs, err := legacyRows[legacyRecurrence](tx, "recurrences")
		if err != nil {
			return err
		}
		comps, err := legacyRows[legacyCompletion](tx, "completions")
		if err != nil {
			return err
		}
		now := s.stamp()
		monday := s.Now().AddDate(0, 0, -((int(s.Now().Weekday()) + 6) % 7)).Format(time.DateOnly)

		// The tasks of their own (project 0) become a project "Tasks".
		if slices.ContainsFunc(tasks, func(t legacyTask) bool { return t.ProjectID == 0 }) {
			projects = append(projects, legacyProject{ID: 0, Name: "Tasks"})
		}
		newID := map[int64]int64{}
		for _, p := range projects {
			if p.Archived {
				continue
			}
			var open []legacyTask
			for _, t := range tasks {
				if t.ProjectID == p.ID && t.Done == "" {
					open = append(open, t)
				}
			}
			step := 1.0
			if len(open) > 0 {
				var sum float64
				for _, t := range open {
					sum += t.Weight
				}
				step = sum / float64(len(open))
			}
			left := step*float64(len(open)) + p.Rest
			color, err := nextColor(tx)
			if err != nil {
				return err
			}
			res, err := tx.Exec(`INSERT INTO projects (name, date, step_hours, unsplit, first_estimate, note, created, color) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				p.Name, nullable(p.Deadline), round2(step), p.Rest, round2(left), p.Note, now, color)
			if err != nil {
				return err
			}
			newID[p.ID], _ = res.LastInsertId()
		}

		slices.SortStableFunc(tasks, func(a, b legacyTask) int {
			if a.ProjectID != b.ProjectID {
				return int(a.ProjectID - b.ProjectID)
			}
			if a.Order != b.Order {
				return a.Order - b.Order
			}
			return int(a.ID - b.ID)
		})
		stepID := map[int64]int64{}
		position := map[int64]int{}
		for _, t := range tasks {
			pid, ok := newID[t.ProjectID]
			if !ok {
				continue
			}
			if t.Done != "" && t.Done < monday {
				continue // done before this week: nothing left to count
			}
			res, err := tx.Exec(`INSERT INTO steps (project_id, title, position, milestone, done, note) VALUES (?, ?, ?, ?, ?, ?)`,
				pid, t.Title, position[pid], nullable(t.Deadline), nullable(t.Done), t.Note)
			if err != nil {
				return err
			}
			position[pid]++
			stepID[t.ID], _ = res.LastInsertId()
		}
		for _, t := range tasks {
			for _, pre := range t.Prereqs {
				a, okA := stepID[t.ID]
				b, okB := stepID[pre]
				if okA && okB {
					if _, err := tx.Exec(`INSERT OR IGNORE INTO links (step_id, waits_for)
						SELECT ?, ? WHERE (SELECT project_id FROM steps WHERE id = ?) != (SELECT project_id FROM steps WHERE id = ?)`, a, b, a, b); err != nil {
						return err
					}
				}
			}
		}

		recID := map[int64]int64{}
		for i, r := range recs {
			per := r.PerWeek
			if per < 1 || per > 7 {
				per = 7
			}
			res, err := tx.Exec(`INSERT INTO recurrences (title, per_week, days, position) VALUES (?, ?, ?, ?)`, r.Title, per, formatDays(r.Days), i)
			if err != nil {
				return err
			}
			recID[r.ID], _ = res.LastInsertId()
		}
		for _, c := range comps {
			if id, ok := recID[c.RecurrenceID]; ok && c.Day >= monday {
				if _, err := tx.Exec(`INSERT OR IGNORE INTO completions (recurrence_id, day) VALUES (?, ?)`, id, c.Day); err != nil {
					return err
				}
			}
		}

		// The master password (same hash format as the kit's).
		var authJSON string
		err = tx.QueryRow(`SELECT value FROM legacy_meta WHERE key = 'auth'`).Scan(&authJSON)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		var auth struct {
			PasswordHash string `json:"password_hash"`
		}
		_ = json.Unmarshal([]byte(authJSON), &auth)
		if strings.HasPrefix(auth.PasswordHash, "v2$") {
			if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS auth_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO auth_settings (key, value) VALUES ('password_hash', ?)`, auth.PasswordHash); err != nil {
				return err
			}
		}

		for _, t := range append([]string{"meta"}, legacyLists...) {
			if _, err := tx.Exec(fmt.Sprintf(`DROP TABLE IF EXISTS %q`, "legacy_"+t)); err != nil {
				return err
			}
		}
		return nil
	})
}

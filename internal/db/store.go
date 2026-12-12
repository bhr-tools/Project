package db

import (
	"database/sql"
	"strings"
)

// AddProject creates a project.
func (s *Store) AddProject(in ProjectInput) (id int64, err error) {
	err = s.edit(func(e *editor) error { id, err = e.addProject(in); return err })
	return id, err
}

// UpdateProject changes a project.
func (s *Store) UpdateProject(id int64, in ProjectInput) error {
	return s.edit(func(e *editor) error { return e.updateProject(id, in) })
}

// AddStep adds a step after the step after (0: at the end, -1: first).
func (s *Store) AddStep(projectID, after int64, in StepInput) (id int64, err error) {
	err = s.edit(func(e *editor) error { id, err = e.addStep(projectID, after, in); return err })
	return id, err
}

// UpdateStep changes a step (title, milestone, note, done).
func (s *Store) UpdateStep(id int64, in StepInput) error {
	return s.edit(func(e *editor) error { return e.updateStep(id, in) })
}

// MoveStep puts a step before another (0: at the end), in a project (0: its own).
func (s *Store) MoveStep(id, projectID, before int64) error {
	return s.edit(func(e *editor) error { return e.moveStep(id, projectID, before) })
}

// Link makes a step wait for a step of another project.
func (s *Store) Link(step, waitsFor int64) error {
	return s.edit(func(e *editor) error { return e.link(step, waitsFor) })
}

// Unlink removes a link.
func (s *Store) Unlink(step, waitsFor int64) error {
	return s.edit(func(e *editor) error { return e.unlink(step, waitsFor) })
}

// ---------------------------------------------------------------------------
// Deletions and their undo
// ---------------------------------------------------------------------------

// Snapshot is what a deletion removed, to put back (Undo).
type Snapshot struct {
	Projects    []map[string]any `json:"projects,omitempty"`
	Steps       []map[string]any `json:"steps,omitempty"`
	Links       []map[string]any `json:"links,omitempty"`
	Measures    []map[string]any `json:"measures,omitempty"`
	Recurrences []map[string]any `json:"recurrences,omitempty"`
	Completions []map[string]any `json:"completions,omitempty"`
	Settings    []map[string]any `json:"settings,omitempty"`
	Removed     []map[string]any `json:"removed,omitempty"` // removed_steps
}

func dump(q querier, query string, args ...any) ([]map[string]any, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, c := range cols {
			m[c] = vals[i]
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// The columns a snapshot may put back, per table.
var snapshotColumns = map[string][]string{
	"projects":      {"id", "name", "date", "weekly", "step_hours", "unsplit", "first_estimate", "note", "created", "closing", "single"},
	"steps":         {"id", "project_id", "title", "position", "milestone", "done", "note"},
	"links":         {"step_id", "waits_for"},
	"measures":      {"id", "project_id", "at", "since", "hours", "steps"},
	"recurrences":   {"id", "title", "per_week", "days", "position", "minutes"},
	"completions":   {"recurrence_id", "day"},
	"settings":      {"key", "value"},
	"removed_steps": {"id", "project_id", "step_id", "title", "note", "day", "kind", "reviewed"},
}

func restore(q querier, table string, rows []map[string]any) error {
	cols := snapshotColumns[table]
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ")
	for _, r := range rows {
		args := make([]any, len(cols))
		for i, c := range cols {
			v := r[c]
			if f, ok := v.(float64); ok && (strings.HasSuffix(c, "id") || c == "position" || c == "per_week" || c == "steps" || c == "waits_for") {
				v = int64(f) // JSON numbers come back as floats
			}
			args[i] = v
		}
		if _, err := q.Exec(`INSERT OR REPLACE INTO `+table+` (`+strings.Join(cols, ", ")+`) VALUES (`+marks+`)`, args...); err != nil {
			return err
		}
	}
	return nil
}

// Restore puts back what a deletion removed.
func (s *Store) Restore(snap Snapshot) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, t := range []struct {
			name string
			rows []map[string]any
		}{
			{"projects", snap.Projects}, {"steps", snap.Steps}, {"links", snap.Links}, {"measures", snap.Measures},
			{"recurrences", snap.Recurrences}, {"completions", snap.Completions}, {"removed_steps", snap.Removed},
		} {
			if err := restore(tx, t.name, t.rows); err != nil {
				return err
			}
		}
		// A step put back is no longer a deleted one.
		for _, st := range snap.Steps {
			if _, err := tx.Exec(`DELETE FROM removed_steps WHERE step_id = ?`, toInt(st["id"])); err != nil {
				return err
			}
		}
		// Positions may collide with steps added since: renumber.
		e := &editor{q: tx}
		seen := map[int64]bool{}
		for _, st := range snap.Steps {
			pid := toInt(st["project_id"])
			if seen[pid] {
				continue
			}
			seen[pid] = true
			ids, err := e.order(pid)
			if err != nil {
				return err
			}
			if err := e.renumber(ids); err != nil {
				return err
			}
		}
		return nil
	})
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	}
	return 0
}

// DeleteStep deletes a step and returns what to put back.
func (s *Store) DeleteStep(id int64) (snap Snapshot, err error) {
	err = s.edit(func(e *editor) error {
		if snap.Steps, err = dump(e.q, `SELECT * FROM steps WHERE id = ?`, id); err != nil {
			return err
		}
		if len(snap.Steps) == 0 {
			return ErrNotFound
		}
		if snap.Links, err = dump(e.q, `SELECT * FROM links WHERE step_id = ? OR waits_for = ?`, id, id); err != nil {
			return err
		}
		// Kept for /project (an open step: a done one is already known).
		if _, err := e.q.Exec(`INSERT INTO removed_steps (project_id, step_id, title, note, day, kind)
			SELECT project_id, id, title, note, ?, 'deleted' FROM steps WHERE id = ? AND done IS NULL`, e.today, id); err != nil {
			return err
		}
		return e.deleteStep(id)
	})
	return snap, err
}

// DeleteProject deletes a project. One with work sessions waits to be closed
// by /project (its last measure); closing reports that.
func (s *Store) DeleteProject(id int64) (snap Snapshot, closing bool, err error) {
	err = s.edit(func(e *editor) error {
		p, err := e.project(id)
		if err != nil {
			return err
		}
		var sessions int
		if err := e.q.QueryRow(`SELECT count(*) FROM work_sessions WHERE project_id = ?`, id).Scan(&sessions); err != nil {
			return err
		}
		if sessions > 0 && p.Closing == "" {
			closing = true
			_, err := e.q.Exec(`UPDATE projects SET closing = ? WHERE id = ?`, e.stamp, id)
			return err
		}
		if snap, err = projectSnapshot(e.q, id); err != nil {
			return err
		}
		return e.deleteProject(id)
	})
	return snap, closing, err
}

func projectSnapshot(q querier, id int64) (snap Snapshot, err error) {
	if snap.Projects, err = dump(q, `SELECT * FROM projects WHERE id = ?`, id); err != nil {
		return
	}
	if snap.Steps, err = dump(q, `SELECT * FROM steps WHERE project_id = ?`, id); err != nil {
		return
	}
	if snap.Links, err = dump(q, `SELECT * FROM links WHERE step_id IN (SELECT id FROM steps WHERE project_id = ?)
		OR waits_for IN (SELECT id FROM steps WHERE project_id = ?)`, id, id); err != nil {
		return
	}
	if snap.Measures, err = dump(q, `SELECT * FROM measures WHERE project_id = ?`, id); err != nil {
		return
	}
	snap.Removed, err = dump(q, `SELECT * FROM removed_steps WHERE project_id = ?`, id)
	return
}

// Reopen takes a project back from the ones waiting to be closed.
func (s *Store) Reopen(id int64) error {
	res, err := s.db.Exec(`UPDATE projects SET closing = NULL WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Forget deletes a project waiting to be closed, without its last measure.
func (s *Store) Forget(id int64) (snap Snapshot, err error) {
	err = s.edit(func(e *editor) error {
		if snap, err = projectSnapshot(e.q, id); err != nil {
			return err
		}
		return e.deleteProject(id)
	})
	return snap, err
}

// Reset empties a project to plan it again: its open steps and their links
// go, the hours they held stay as work not split yet, and the steps done are
// kept for the measures. The project then asks for /project.
func (s *Store) Reset(id int64) (snap Snapshot, err error) {
	err = s.edit(func(e *editor) error {
		p, err := e.project(id)
		if err != nil {
			return err
		}
		if p.Single {
			return invalid("A single task has nothing to split")
		}
		if snap, err = projectSnapshot(e.q, id); err != nil {
			return err
		}
		var open int
		if err := e.q.QueryRow(`SELECT count(*) FROM steps WHERE project_id = ? AND done IS NULL`, id).Scan(&open); err != nil {
			return err
		}
		left := float64(open)*p.StepHours + p.Unsplit
		if left <= 0 {
			left = p.StepHours // at least something to split, so the alert shows
		}
		if _, err := e.q.Exec(`DELETE FROM links WHERE step_id IN (SELECT id FROM steps WHERE project_id = ? AND done IS NULL)
			OR waits_for IN (SELECT id FROM steps WHERE project_id = ? AND done IS NULL)`, id, id); err != nil {
			return err
		}
		if _, err := e.q.Exec(`INSERT INTO removed_steps (project_id, step_id, title, note, day, kind)
			SELECT project_id, id, title, note, ?, 'reset' FROM steps WHERE project_id = ? AND done IS NULL`, e.today, id); err != nil {
			return err
		}
		if _, err := e.q.Exec(`DELETE FROM steps WHERE project_id = ? AND done IS NULL`, id); err != nil {
			return err
		}
		ids, err := e.order(id)
		if err != nil {
			return err
		}
		if err := e.renumber(ids); err != nil {
			return err
		}
		_, err = e.q.Exec(`UPDATE projects SET unsplit = ? WHERE id = ?`, round2(left), id)
		return err
	})
	return snap, err
}

// ---------------------------------------------------------------------------
// Recurrences
// ---------------------------------------------------------------------------

// RecurrenceInput creates or changes a recurrence.
type RecurrenceInput struct {
	Title   *string `json:"title"`
	PerWeek *int    `json:"per_week"`
	Days    *[]int  `json:"days"`
	Minutes *int    `json:"minutes"` // 0, 30 or 60
}

// SaveRecurrence creates (id 0) or changes a recurrence.
func (s *Store) SaveRecurrence(id int64, in RecurrenceInput) (int64, error) {
	err := s.tx(func(tx *sql.Tx) error {
		if id == 0 {
			if in.Title == nil || clean(*in.Title) == "" {
				return invalid("A recurrence needs a title")
			}
			if err := checkLen("The title", clean(*in.Title), maxTitle); err != nil {
				return err
			}
			var pos int
			if err := tx.QueryRow(`SELECT coalesce(max(position), -1) + 1 FROM recurrences`).Scan(&pos); err != nil {
				return err
			}
			res, err := tx.Exec(`INSERT INTO recurrences (title, position) VALUES (?, ?)`, clean(*in.Title), pos)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
		} else if ok, err := exists(tx, `SELECT 1 FROM recurrences WHERE id = ?`, id); err != nil {
			return err
		} else if !ok {
			return ErrNotFound
		}
		if in.Title != nil {
			if clean(*in.Title) == "" {
				return invalid("A recurrence needs a title")
			}
			if err := checkLen("The title", clean(*in.Title), maxTitle); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE recurrences SET title = ? WHERE id = ?`, clean(*in.Title), id); err != nil {
				return err
			}
		}
		if in.PerWeek != nil {
			if *in.PerWeek < 1 || *in.PerWeek > 7 {
				return invalid("Times a week: from 1 to 7")
			}
			if _, err := tx.Exec(`UPDATE recurrences SET per_week = ? WHERE id = ?`, *in.PerWeek, id); err != nil {
				return err
			}
		}
		if in.Days != nil {
			if _, err := tx.Exec(`UPDATE recurrences SET days = ? WHERE id = ?`, formatDays(*in.Days), id); err != nil {
				return err
			}
		}
		if in.Minutes != nil {
			if m := *in.Minutes; m != 0 && m != 30 && m != 60 {
				return invalid("Time: none, 30 min or 1 h (longer: a weekly project)")
			}
			if _, err := tx.Exec(`UPDATE recurrences SET minutes = ? WHERE id = ?`, *in.Minutes, id); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func exists(q querier, query string, args ...any) (bool, error) {
	var one int
	err := q.QueryRow(query, args...).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// DeleteRecurrence deletes a recurrence and returns what to put back.
func (s *Store) DeleteRecurrence(id int64) (snap Snapshot, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		if snap.Recurrences, err = dump(tx, `SELECT * FROM recurrences WHERE id = ?`, id); err != nil {
			return err
		}
		if len(snap.Recurrences) == 0 {
			return ErrNotFound
		}
		if snap.Completions, err = dump(tx, `SELECT * FROM completions WHERE recurrence_id = ?`, id); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM recurrences WHERE id = ?`, id)
		return err
	})
	return snap, err
}

// MoveRecurrence puts a recurrence at index.
func (s *Store) MoveRecurrence(id int64, index int) error {
	return s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id FROM recurrences ORDER BY position, id`)
		if err != nil {
			return err
		}
		var ids []int64
		for rows.Next() {
			var x int64
			if err := rows.Scan(&x); err != nil {
				rows.Close()
				return err
			}
			if x != id {
				ids = append(ids, x)
			}
		}
		rows.Close()
		index = max(0, min(index, len(ids)))
		ids = append(ids[:index], append([]int64{id}, ids[index:]...)...)
		for i, x := range ids {
			if _, err := tx.Exec(`UPDATE recurrences SET position = ? WHERE id = ?`, i, x); err != nil {
				return err
			}
		}
		return nil
	})
}

// MarkRecurrence records (or removes) a recurrence done on day.
func (s *Store) MarkRecurrence(id int64, day string, done bool) error {
	if err := checkDate(day); err != nil || day == "" {
		return invalid("Which day?")
	}
	if ok, err := exists(s.db, `SELECT 1 FROM recurrences WHERE id = ?`, id); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	if done {
		_, err := s.db.Exec(`INSERT OR IGNORE INTO completions (recurrence_id, day) VALUES (?, ?)`, id, day)
		return err
	}
	_, err := s.db.Exec(`DELETE FROM completions WHERE recurrence_id = ? AND day = ?`, id, day)
	return err
}

// PurgeSingles deletes the single tasks done before today.
func (s *Store) PurgeSingles(today string) error {
	_, err := s.db.Exec(`DELETE FROM projects WHERE single = 1 AND closing IS NULL
		AND NOT EXISTS (SELECT 1 FROM steps WHERE project_id = projects.id AND (done IS NULL OR done >= ?))
		AND EXISTS (SELECT 1 FROM steps WHERE project_id = projects.id)`, today)
	return err
}

package db

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
)

// Every change goes through an editor on a transaction, so that the API and
// the proposals of /project share the same checks.
type editor struct {
	q     querier
	today string
	stamp string
}

func (s *Store) edit(fn func(e *editor) error) error {
	return s.tx(func(tx *sql.Tx) error { return fn(&editor{q: tx, today: s.today(), stamp: s.stamp()}) })
}

// ProjectInput creates or changes a project; nil fields stay as they are.
type ProjectInput struct {
	Name    *string  `json:"name"`
	Date    *string  `json:"date"`   // "" removes the date
	Weekly  *float64 `json:"weekly"` // 0 removes the rhythm
	Left    *float64 `json:"left"`   // hours left, the whole project
	Unsplit *float64 `json:"unsplit"`
	Note    *string  `json:"note"`
	Single  bool     `json:"single"` // creation only: a single task, its one step named after it
}

func (e *editor) addProject(in ProjectInput) (int64, error) {
	if in.Name == nil || clean(*in.Name) == "" {
		return 0, invalid("A project needs a name")
	}
	if err := checkLen("The name", clean(*in.Name), maxTitle); err != nil {
		return 0, err
	}
	if err := checkInput(in); err != nil {
		return 0, err
	}
	color, err := nextColor(e.q)
	if err != nil {
		return 0, err
	}
	res, err := e.q.Exec(`INSERT INTO projects (name, created, color) VALUES (?, ?, ?)`, clean(*in.Name), e.stamp, color)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	// A project that was deleted for good may have left its id, and so its hours, behind.
	if _, err := e.q.Exec(`DELETE FROM work_sessions WHERE project_id = ?`, id); err != nil {
		return 0, err
	}
	if in.Single {
		title := clean(*in.Name)
		if _, err := e.q.Exec(`UPDATE projects SET single = 1 WHERE id = ?`, id); err != nil {
			return 0, err
		}
		if _, err := e.addStep(id, 0, StepInput{Title: &title}); err != nil {
			return 0, err
		}
		if in.Left == nil {
			one := 1.0
			in.Left = &one
		}
		zero := 0.0
		in.Unsplit = &zero
	}
	in.Name = nil
	return id, e.updateProject(id, in)
}

func (e *editor) project(id int64) (Project, error) {
	var p Project
	err := e.q.QueryRow(`SELECT id, name, coalesce(date, ''), weekly, step_hours, unsplit, coalesce(closing, '') FROM projects WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Date, &p.Weekly, &p.StepHours, &p.Unsplit, &p.Closing)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (e *editor) updateProject(id int64, in ProjectInput) error {
	p, err := e.project(id)
	if err != nil {
		return err
	}
	if err := checkInput(in); err != nil {
		return err
	}
	if in.Name != nil {
		if clean(*in.Name) == "" {
			return invalid("A project needs a name")
		}
		if err := checkLen("The name", clean(*in.Name), maxTitle); err != nil {
			return err
		}
		if _, err := e.q.Exec(`UPDATE projects SET name = ? WHERE id = ?`, clean(*in.Name), id); err != nil {
			return err
		}
		// A single task's step carries its name.
		if _, err := e.q.Exec(`UPDATE steps SET title = ? WHERE project_id = ? AND (SELECT single FROM projects WHERE id = ?) = 1`, clean(*in.Name), id, id); err != nil {
			return err
		}
	}
	if in.Date != nil {
		if err := checkDate(*in.Date); err != nil {
			return err
		}
		if _, err := e.q.Exec(`UPDATE projects SET date = ? WHERE id = ?`, nullable(*in.Date), id); err != nil {
			return err
		}
		if *in.Date != "" {
			zero := 0.0
			in.Weekly = &zero // a date and a rhythm exclude each other
		}
	}
	if in.Weekly != nil {
		if *in.Weekly < 0 || *in.Weekly > 100 {
			return invalid("Hours a week: between 0 and 100")
		}
		if *in.Weekly > 0 && p.Date != "" && (in.Date == nil || *in.Date != "") {
			if _, err := e.q.Exec(`UPDATE projects SET date = NULL WHERE id = ?`, id); err != nil {
				return err
			}
		}
		if _, err := e.q.Exec(`UPDATE projects SET weekly = ? WHERE id = ?`, *in.Weekly, id); err != nil {
			return err
		}
	}
	if in.Note != nil {
		if _, err := e.q.Exec(`UPDATE projects SET note = ? WHERE id = ?`, *in.Note, id); err != nil {
			return err
		}
	}
	if in.Left != nil || in.Unsplit != nil {
		return e.setLeft(id, in.Left, in.Unsplit)
	}
	return nil
}

// setLeft sets the hours left of the whole project. The work not split yet
// keeps its share (or the one given); the rest is spread over the open
// steps, which are of comparable size.
func (e *editor) setLeft(id int64, left, unsplit *float64) error {
	p, err := e.project(id)
	if err != nil {
		return err
	}
	var open int
	if err := e.q.QueryRow(`SELECT count(*) FROM steps WHERE project_id = ? AND done IS NULL`, id).Scan(&open); err != nil {
		return err
	}
	u := p.Unsplit
	if unsplit != nil {
		if *unsplit < 0 || *unsplit > 10000 {
			return invalid("Hours not split yet: between 0 and 10000")
		}
		u = *unsplit
	}
	total := float64(open)*p.StepHours + p.Unsplit
	if left != nil {
		if *left < 0 || *left > 10000 {
			return invalid("Hours left: between 0 and 10000")
		}
		total = *left
	} else if unsplit != nil {
		total = float64(open)*p.StepHours + u
	}
	step := p.StepHours
	if open > 0 {
		if u > total {
			u = total
		}
		step = math.Max(0.05, (total-u)/float64(open))
	} else {
		u = total
	}
	_, err = e.q.Exec(`UPDATE projects SET step_hours = ?, unsplit = ?, first_estimate = coalesce(first_estimate, ?) WHERE id = ?`,
		round2(step), round2(u), round2(float64(open)*step+u), id)
	return err
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// StepInput creates or changes a step; nil fields stay as they are.
type StepInput struct {
	Title     *string `json:"title"`
	Milestone *string `json:"milestone"` // "" removes it
	Note      *string `json:"note"`
	Done      *bool   `json:"done"`
}

// addStep puts a new step after the step after (0: at the end, -1: first).
func (e *editor) addStep(projectID int64, after int64, in StepInput) (int64, error) {
	if _, err := e.project(projectID); err != nil {
		return 0, err
	}
	if in.Title == nil || clean(*in.Title) == "" {
		return 0, invalid("A step needs a title")
	}
	if err := checkLen("The title", clean(*in.Title), maxTitle); err != nil {
		return 0, err
	}
	if in.Note != nil {
		if err := checkLen("The note", *in.Note, maxNote); err != nil {
			return 0, err
		}
	}
	ids, err := e.order(projectID)
	if err != nil {
		return 0, err
	}
	at := len(ids)
	switch {
	case after == -1:
		at = 0
	case after > 0:
		k := indexOf(ids, after)
		if k < 0 {
			return 0, invalid("The step to add after is not in this project")
		}
		at = k + 1
	}
	if len(ids) > 0 {
		// A second step makes a single task a project.
		if _, err := e.q.Exec(`UPDATE projects SET single = 0 WHERE id = ?`, projectID); err != nil {
			return 0, err
		}
	}
	res, err := e.q.Exec(`INSERT INTO steps (project_id, title, position) VALUES (?, ?, ?)`, projectID, clean(*in.Title), at)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	ids = append(ids[:at], append([]int64{id}, ids[at:]...)...)
	if err := e.renumber(ids); err != nil {
		return 0, err
	}
	in.Title = nil
	return id, e.updateStep(id, in)
}

func indexOf(ids []int64, id int64) int {
	for i, x := range ids {
		if x == id {
			return i
		}
	}
	return -1
}

func (e *editor) order(projectID int64) ([]int64, error) {
	rows, err := e.q.Query(`SELECT id FROM steps WHERE project_id = ? ORDER BY position, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (e *editor) renumber(ids []int64) error {
	for i, id := range ids {
		if _, err := e.q.Exec(`UPDATE steps SET position = ? WHERE id = ?`, i, id); err != nil {
			return err
		}
	}
	return nil
}

func (e *editor) step(id int64) (Step, error) {
	var st Step
	err := e.q.QueryRow(`SELECT id, project_id, title, position, coalesce(milestone, ''), coalesce(done, '') FROM steps WHERE id = ?`, id).
		Scan(&st.ID, &st.ProjectID, &st.Title, &st.Position, &st.Milestone, &st.Done)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

func (e *editor) updateStep(id int64, in StepInput) error {
	if _, err := e.step(id); err != nil {
		return err
	}
	if in.Title != nil {
		if clean(*in.Title) == "" {
			return invalid("A step needs a title")
		}
		if err := checkLen("The title", clean(*in.Title), maxTitle); err != nil {
			return err
		}
		if _, err := e.q.Exec(`UPDATE steps SET title = ? WHERE id = ?`, clean(*in.Title), id); err != nil {
			return err
		}
	}
	if in.Milestone != nil {
		if err := checkDate(*in.Milestone); err != nil {
			return err
		}
		if _, err := e.q.Exec(`UPDATE steps SET milestone = ? WHERE id = ?`, nullable(*in.Milestone), id); err != nil {
			return err
		}
	}
	if in.Note != nil {
		if err := checkLen("The note", *in.Note, maxNote); err != nil {
			return err
		}
		if _, err := e.q.Exec(`UPDATE steps SET note = ? WHERE id = ?`, *in.Note, id); err != nil {
			return err
		}
	}
	if in.Done != nil {
		done := any(nil)
		if *in.Done {
			done = e.today
		}
		if _, err := e.q.Exec(`UPDATE steps SET done = ? WHERE id = ?`, done, id); err != nil {
			return err
		}
	}
	return nil
}

// moveStep puts a step right before the step before (0: at the end), in a
// project (its own, or another: its links to that project's steps go, a
// link stays between projects only).
func (e *editor) moveStep(id, projectID, before int64) error {
	st, err := e.step(id)
	if err != nil {
		return err
	}
	if projectID == 0 {
		projectID = st.ProjectID
	}
	if _, err := e.project(projectID); err != nil {
		return err
	}
	if projectID != st.ProjectID {
		if _, err := e.q.Exec(`UPDATE steps SET project_id = ? WHERE id = ?`, projectID, id); err != nil {
			return err
		}
		if _, err := e.q.Exec(`DELETE FROM links WHERE (step_id = ? AND waits_for IN (SELECT id FROM steps WHERE project_id = ?))
			OR (waits_for = ? AND step_id IN (SELECT id FROM steps WHERE project_id = ?))`, id, projectID, id, projectID); err != nil {
			return err
		}
		old, err := e.order(st.ProjectID)
		if err != nil {
			return err
		}
		if err := e.renumber(old); err != nil {
			return err
		}
	}
	ids, err := e.order(projectID)
	if err != nil {
		return err
	}
	k := indexOf(ids, id)
	ids = append(ids[:k], ids[k+1:]...)
	index := len(ids)
	if before != 0 {
		if index = indexOf(ids, before); index < 0 {
			return invalid("The step to put it before is not in that project")
		}
	}
	ids = append(ids[:index], append([]int64{id}, ids[index:]...)...)
	if err := e.renumber(ids); err != nil {
		return err
	}
	return e.checkCycles()
}

func (e *editor) deleteStep(id int64) error {
	st, err := e.step(id)
	if err != nil {
		return err
	}
	if _, err := e.q.Exec(`DELETE FROM steps WHERE id = ?`, id); err != nil {
		return err
	}
	ids, err := e.order(st.ProjectID)
	if err != nil {
		return err
	}
	return e.renumber(ids)
}

// link makes step wait for waitsFor, a step of another project.
func (e *editor) link(step, waitsFor int64) error {
	a, err := e.step(step)
	if err != nil {
		return err
	}
	b, err := e.step(waitsFor)
	if err != nil {
		return err
	}
	if a.ProjectID == b.ProjectID {
		return invalid("Within a project the steps already follow their order: a step only waits for a step of another project")
	}
	if _, err := e.q.Exec(`INSERT OR IGNORE INTO links (step_id, waits_for) VALUES (?, ?)`, step, waitsFor); err != nil {
		return err
	}
	return e.checkCycles()
}

func (e *editor) unlink(step, waitsFor int64) error {
	_, err := e.q.Exec(`DELETE FROM links WHERE step_id = ? AND waits_for = ?`, step, waitsFor)
	return err
}

// checkCycles refuses a plan where a step would, through the order of the
// projects and the links, wait for itself.
func (e *editor) checkCycles() error {
	next := map[int64][]int64{} // step → the steps that come after it
	rows, err := e.q.Query(`SELECT id, project_id FROM steps ORDER BY project_id, position, id`)
	if err != nil {
		return err
	}
	var prev, prevProject int64
	for rows.Next() {
		var id, pid int64
		if err := rows.Scan(&id, &pid); err != nil {
			rows.Close()
			return err
		}
		if pid == prevProject && prev != 0 {
			next[prev] = append(next[prev], id)
		}
		prev, prevProject = id, pid
	}
	rows.Close()
	lr, err := e.q.Query(`SELECT step_id, waits_for FROM links`)
	if err != nil {
		return err
	}
	for lr.Next() {
		var a, b int64
		if err := lr.Scan(&a, &b); err != nil {
			lr.Close()
			return err
		}
		next[b] = append(next[b], a)
	}
	lr.Close()
	state := map[int64]int{} // 1: visiting, 2: done
	var visit func(int64) bool
	visit = func(n int64) bool {
		switch state[n] {
		case 1:
			return false
		case 2:
			return true
		}
		state[n] = 1
		for _, m := range next[n] {
			if !visit(m) {
				return false
			}
		}
		state[n] = 2
		return true
	}
	for n := range next {
		if !visit(n) {
			return invalid("That link would make a step wait for itself (through the order of the projects)")
		}
	}
	return nil
}

func (e *editor) addMeasure(projectID int64, since string, hours float64, steps int, fromWork bool) error {
	if _, err := e.project(projectID); err != nil {
		return err
	}
	if fromWork {
		// The hours worked since the last measure (or since the project began), up to this very moment:
		// counted when the proposal is applied, so what was worked while it waited for review is not lost.
		from, err := e.measureStart(projectID)
		if err != nil {
			return err
		}
		to, err := time.Parse(time.RFC3339, e.stamp)
		if err != nil {
			return err
		}
		work, err := readWork(e.q)
		if err != nil {
			return err
		}
		hours = HoursBetween(work, projectID, from, to)
		if since == "" {
			since = from.In(to.Location()).Format(time.DateOnly)
		}
	}
	if err := checkDate(since); err != nil || since == "" {
		return invalid("A measure needs the day its period starts")
	}
	if hours < 0 || steps < 0 {
		return invalid("A measure cannot be negative")
	}
	_, err := e.q.Exec(`INSERT INTO measures (project_id, at, since, hours, steps) VALUES (?, ?, ?, ?, ?)`, projectID, e.stamp, since, hours, steps)
	return err
}

// measureStart is when the next measure of a project begins: the last
// measure, or the creation of the project when it has none.
func (e *editor) measureStart(projectID int64) (time.Time, error) {
	var at string
	err := e.q.QueryRow(`SELECT at FROM measures WHERE project_id = ? ORDER BY at DESC, id DESC LIMIT 1`, projectID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		err = e.q.QueryRow(`SELECT created FROM projects WHERE id = ?`, projectID).Scan(&at)
	}
	if err != nil {
		return time.Time{}, err
	}
	from, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, nil // a date that cannot be read: count everything
	}
	return from, nil
}

// NotebookMax bounds Claude's notebook: it is condensed, never a log.
const NotebookMax = 20000

// setNotebook replaces Claude's notebook (the calibration text) with a new
// version: /project rewrites it whole at every pass. Its lines are kept.
func (e *editor) setNotebook(text string) error {
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	text = strings.TrimSpace(strings.Join(lines, "\n"))
	if text == "" {
		return invalid("An empty notebook")
	}
	if len(text) > NotebookMax {
		return invalid("The notebook is %d characters long: %d at most, condense it", len(text), NotebookMax)
	}
	_, err := e.q.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, CalibrationKey, text+"\n")
	return err
}

// reviewed marks the steps deleted in a project as seen by /project.
func (e *editor) reviewed(projectID int64) error {
	_, err := e.q.Exec(`UPDATE removed_steps SET reviewed = 1 WHERE project_id = ?`, projectID)
	return err
}

func (e *editor) appendCalibration(line string) error {
	line = clean(line)
	if line == "" {
		return nil
	}
	var cur string
	if err := e.q.QueryRow(`SELECT coalesce((SELECT value FROM settings WHERE key = ?), '')`, CalibrationKey).Scan(&cur); err != nil {
		return err
	}
	if cur != "" && cur[len(cur)-1] != '\n' {
		cur += "\n"
	}
	_, err := e.q.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, CalibrationKey, cur+line+"\n")
	return err
}

func (e *editor) deleteProject(id int64) error {
	res, err := e.q.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

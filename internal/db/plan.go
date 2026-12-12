package db

import (
	"database/sql"
	"slices"
	"strconv"
	"strings"
)

// Project as stored.
type Project struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Date          string   `json:"date"`   // "" for a project without a date
	Weekly        float64  `json:"weekly"` // hours a week (0: none)
	StepHours     float64  `json:"step_hours"`
	Unsplit       float64  `json:"unsplit"`
	FirstEstimate *float64 `json:"first_estimate"`
	Note          string   `json:"note"`
	Created       string   `json:"created"`
	Closing       string   `json:"closing"` // deleted, waiting for its last measure
	Single        bool     `json:"single"`  // a single task: one step, deleted the day after it is done
	Color         string   `json:"color"`   // given at creation (kit palette), never changed
	Steps         []Step   `json:"steps"`
}

// Step as stored, with the steps it waits for.
type Step struct {
	ID        int64   `json:"id"`
	ProjectID int64   `json:"project_id"`
	Title     string  `json:"title"`
	Position  int     `json:"position"`
	Milestone string  `json:"milestone"`
	Done      string  `json:"done"`
	Note      string  `json:"note"`
	WaitsFor  []int64 `json:"waits_for"`
}

// Measure is a reading of the real hours, frozen when it was taken.
type Measure struct {
	ID        int64   `json:"id"`
	ProjectID int64   `json:"project_id"`
	At        string  `json:"at"`
	Since     string  `json:"since"`
	Hours     float64 `json:"hours"`
	Steps     int     `json:"steps"`
}

// Recurrence is something to do on some days of every week.
type Recurrence struct {
	ID       int64    `json:"id"`
	Title    string   `json:"title"`
	PerWeek  int      `json:"per_week"`
	Days     []int    `json:"days"`
	Position int      `json:"position"`
	Minutes  int      `json:"minutes"` // its time: 0, 30 or 60
	Done     []string `json:"done"`    // the days it was done, this week and before
}

// Plan is everything at once.
type Plan struct {
	Projects    []Project     `json:"projects"`
	Measures    []Measure     `json:"measures"`
	Work        []WorkSession `json:"-"` // the real hours, summed by the callers that need them
	Recurrences []Recurrence  `json:"recurrences"`
	Calibration string        `json:"calibration"`
	Removed     []Removed     `json:"removed"` // steps deleted in the app, not yet seen by /project
}

// Removed is a step Ben deleted in the app (kind deleted) or that went with
// a Reset (kind reset).
type Removed struct {
	ProjectID int64  `json:"project_id"`
	Title     string `json:"title"`
	Note      string `json:"note,omitempty"`
	Day       string `json:"day"`
	Kind      string `json:"kind"`
}

// Plan reads everything. Completions are kept from since on.
func (s *Store) Plan(since string) (*Plan, error) {
	p := &Plan{Projects: []Project{}, Measures: []Measure{}, Work: []WorkSession{}, Recurrences: []Recurrence{}}
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		if p.Projects, err = readProjects(tx); err != nil {
			return err
		}
		if p.Measures, err = readMeasures(tx); err != nil {
			return err
		}
		if p.Work, err = readWork(tx); err != nil {
			return err
		}
		if p.Recurrences, err = readRecurrences(tx, since); err != nil {
			return err
		}
		if p.Removed, err = readRemoved(tx); err != nil {
			return err
		}
		return tx.QueryRow(`SELECT coalesce((SELECT value FROM settings WHERE key = ?), '')`, CalibrationKey).Scan(&p.Calibration)
	})
	return p, err
}

func readRemoved(q querier) ([]Removed, error) {
	rows, err := q.Query(`SELECT project_id, title, note, day, kind FROM removed_steps WHERE reviewed = 0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Removed{}
	for rows.Next() {
		var r Removed
		if err := rows.Scan(&r.ProjectID, &r.Title, &r.Note, &r.Day, &r.Kind); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func readProjects(q querier) ([]Project, error) {
	rows, err := q.Query(`SELECT id, name, coalesce(date, ''), weekly, step_hours, unsplit, first_estimate, note, created, coalesce(closing, ''), single, color
		FROM projects ORDER BY id`)
	if err != nil {
		return nil, err
	}
	list := []Project{}
	index := map[int64]int{}
	for rows.Next() {
		var p Project
		var first sql.NullFloat64
		if err := rows.Scan(&p.ID, &p.Name, &p.Date, &p.Weekly, &p.StepHours, &p.Unsplit, &first, &p.Note, &p.Created, &p.Closing, &p.Single, &p.Color); err != nil {
			rows.Close()
			return nil, err
		}
		if first.Valid {
			p.FirstEstimate = &first.Float64
		}
		p.Steps = []Step{}
		index[p.ID] = len(list)
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	links := map[int64][]int64{}
	lr, err := q.Query(`SELECT step_id, waits_for FROM links ORDER BY step_id, waits_for`)
	if err != nil {
		return nil, err
	}
	for lr.Next() {
		var a, b int64
		if err := lr.Scan(&a, &b); err != nil {
			lr.Close()
			return nil, err
		}
		links[a] = append(links[a], b)
	}
	lr.Close()
	sr, err := q.Query(`SELECT id, project_id, title, position, coalesce(milestone, ''), coalesce(done, ''), note FROM steps ORDER BY project_id, position, id`)
	if err != nil {
		return nil, err
	}
	defer sr.Close()
	for sr.Next() {
		var st Step
		if err := sr.Scan(&st.ID, &st.ProjectID, &st.Title, &st.Position, &st.Milestone, &st.Done, &st.Note); err != nil {
			return nil, err
		}
		st.WaitsFor = links[st.ID]
		if st.WaitsFor == nil {
			st.WaitsFor = []int64{}
		}
		if i, ok := index[st.ProjectID]; ok {
			list[i].Steps = append(list[i].Steps, st)
		}
	}
	return list, sr.Err()
}

func readMeasures(q querier) ([]Measure, error) {
	rows, err := q.Query(`SELECT id, project_id, at, since, hours, steps FROM measures ORDER BY at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Measure{}
	for rows.Next() {
		var m Measure
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.At, &m.Since, &m.Hours, &m.Steps); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func readRecurrences(q querier, since string) ([]Recurrence, error) {
	rows, err := q.Query(`SELECT id, title, per_week, days, position, minutes FROM recurrences ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	list := []Recurrence{}
	for rows.Next() {
		var r Recurrence
		var days string
		if err := rows.Scan(&r.ID, &r.Title, &r.PerWeek, &days, &r.Position, &r.Minutes); err != nil {
			rows.Close()
			return nil, err
		}
		r.Days = parseDays(days)
		r.Done = []string{}
		list = append(list, r)
	}
	rows.Close()
	cr, err := q.Query(`SELECT recurrence_id, day FROM completions WHERE day >= ? ORDER BY day`, since)
	if err != nil {
		return nil, err
	}
	defer cr.Close()
	for cr.Next() {
		var id int64
		var d string
		if err := cr.Scan(&id, &d); err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].ID == id {
				list[i].Done = append(list[i].Done, d)
			}
		}
	}
	return list, cr.Err()
}

func parseDays(s string) []int {
	days := []int{}
	for _, f := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil && n >= 0 && n <= 6 && !slices.Contains(days, n) {
			days = append(days, n)
		}
	}
	slices.Sort(days)
	return days
}

// formatDays stores valid weekdays, sorted, once each.
func formatDays(days []int) string { return fmtInts(parseDays(fmtInts(days))) }

func fmtInts(xs []int) string {
	var b strings.Builder
	for i, x := range xs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(x))
	}
	return b.String()
}

type querier interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

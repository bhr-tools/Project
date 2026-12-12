package db

import (
	"database/sql"
	"strings"
	"time"
)

// A work session is a period of work on one step of a project. It is sent by
// the sessions app (a timer on the user's computer): they are the real hours. The sessions app names the project and the
// step by id, so nothing depends on a name staying the same.

// WorkSession is one period of work. The uuid is chosen by the sender: sending
// the same uuid again replaces the session, so a retry never counts twice.
type WorkSession struct {
	UUID      string `json:"uuid"`
	ProjectID int64  `json:"project_id"`
	StepID    int64  `json:"step_id"` // 0 when the sender did not name a step
	Start     string `json:"start"`   // RFC 3339, UTC
	End       string `json:"end"`     // RFC 3339, UTC: for a running session, the last time it was seen alive
}

// The longest period one session may cover: a longer one is a mistake
// (a timer left on), not work.
const maxWorkSession = 24 * time.Hour

// The uuid is kept as sent, within these bounds (a Swift UUID is 36 characters).
const (
	minUUID = 8
	maxUUID = 64
)

// Hours is how long the session lasted (0 when its dates cannot be read).
func (w WorkSession) Hours() float64 {
	start, err1 := time.Parse(time.RFC3339, w.Start)
	end, err2 := time.Parse(time.RFC3339, w.End)
	if err1 != nil || err2 != nil || end.Before(start) {
		return 0
	}
	return end.Sub(start).Hours()
}

// Day is the calendar day the session started, in loc. A session that crosses
// midnight counts entirely on the day it started.
func (w WorkSession) Day(loc *time.Location) string {
	start, err := time.Parse(time.RFC3339, w.Start)
	if err != nil {
		return ""
	}
	return start.In(loc).Format(time.DateOnly)
}

// Worked is the real time spent on a project.
type Worked struct {
	Total float64            // all the sessions
	Since float64            // the sessions that started on sinceDay or after
	Days  map[string]float64 // hours per day since sinceDay
	Steps map[int64]float64  // hours per step, all the sessions
}

// WorkedOn adds up the sessions of one project. sinceDay is YYYY-MM-DD ("" counts everything as "since").
func WorkedOn(list []WorkSession, projectID int64, sinceDay string, loc *time.Location) Worked {
	w := Worked{Days: map[string]float64{}, Steps: map[int64]float64{}}
	for _, s := range list {
		if s.ProjectID != projectID {
			continue
		}
		h := s.Hours()
		w.Total += h
		w.Steps[s.StepID] += h
		if day := s.Day(loc); day >= sinceDay {
			w.Since += h
			w.Days[day] += h
		}
	}
	return w
}

// PutWorkSession records a session, or replaces the one with the same uuid.
func (s *Store) PutWorkSession(w WorkSession) error {
	w.UUID = strings.ToLower(strings.TrimSpace(w.UUID))
	if n := len(w.UUID); n < minUUID || n > maxUUID {
		return invalid("A work session needs its uuid (%d to %d characters)", minUUID, maxUUID)
	}
	start, err := time.Parse(time.RFC3339, w.Start)
	if err != nil {
		return invalid("The start of a work session is not a date (RFC 3339)")
	}
	end, err := time.Parse(time.RFC3339, w.End)
	if err != nil {
		return invalid("The end of a work session is not a date (RFC 3339)")
	}
	if end.Before(start) {
		return invalid("A work session cannot end before it starts")
	}
	if end.Sub(start) > maxWorkSession {
		return invalid("A work session cannot last more than %d hours", int(maxWorkSession.Hours()))
	}
	if w.StepID < 0 {
		return invalid("A step id cannot be negative")
	}
	return s.tx(func(tx *sql.Tx) error {
		var one int
		if err := tx.QueryRow(`SELECT 1 FROM projects WHERE id = ?`, w.ProjectID).Scan(&one); err != nil {
			return ErrNotFound
		}
		_, err := tx.Exec(`INSERT INTO work_sessions (uuid, project_id, step_id, started, ended) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(uuid) DO UPDATE SET project_id = excluded.project_id, step_id = excluded.step_id, started = excluded.started, ended = excluded.ended`,
			w.UUID, w.ProjectID, w.StepID, start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339))
		return err
	})
}

func readWork(q querier) ([]WorkSession, error) {
	rows, err := q.Query(`SELECT uuid, project_id, step_id, started, ended FROM work_sessions ORDER BY started, uuid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []WorkSession{}
	for rows.Next() {
		var w WorkSession
		if err := rows.Scan(&w.UUID, &w.ProjectID, &w.StepID, &w.Start, &w.End); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

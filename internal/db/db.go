// Package db keeps the projects, their steps, the links between steps, the
// recurrences, the Focus measures and the proposals sent by /project, in one
// SQLite file.
package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bhr-tools/kit/httpx"
	"github.com/bhr-tools/kit/palette"
	kitstore "github.com/bhr-tools/kit/store"
)

// ErrNotFound answers 404 (kit/httpx).
var ErrNotFound = httpx.ErrNotFound

func invalid(format string, args ...any) error { return httpx.Invalid(format, args...) }

var migrations = []string{`
CREATE TABLE projects (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	date TEXT,                          -- YYYY-MM-DD: a dated project
	weekly REAL NOT NULL DEFAULT 0,     -- hours a week, for a project without a date
	step_hours REAL NOT NULL DEFAULT 1, -- what a step is worth (never shown)
	unsplit REAL NOT NULL DEFAULT 0,    -- hours not split yet
	first_estimate REAL,                -- the first hours left set: for the calibration
	focus TEXT NOT NULL DEFAULT '',     -- its name in Focus, while it is open
	note TEXT NOT NULL DEFAULT '',
	created TEXT NOT NULL,
	closing TEXT                        -- deleted, waiting for its last measure
);
CREATE TABLE steps (
	id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	position INTEGER NOT NULL,
	milestone TEXT,
	done TEXT,
	note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX steps_project ON steps(project_id, position);
CREATE TABLE links (
	step_id INTEGER NOT NULL REFERENCES steps(id) ON DELETE CASCADE,
	waits_for INTEGER NOT NULL REFERENCES steps(id) ON DELETE CASCADE,
	PRIMARY KEY (step_id, waits_for)
);
CREATE TABLE recurrences (
	id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	per_week INTEGER NOT NULL DEFAULT 7,
	days TEXT NOT NULL DEFAULT '',      -- weekdays it may fall on, "0,2,4" (0 = Monday); empty: any
	position INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE completions (
	recurrence_id INTEGER NOT NULL REFERENCES recurrences(id) ON DELETE CASCADE,
	day TEXT NOT NULL,
	PRIMARY KEY (recurrence_id, day)
);
CREATE TABLE measures (
	id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	at TEXT NOT NULL,     -- when it was taken
	since TEXT NOT NULL,  -- the period it covers starts here
	hours REAL NOT NULL,  -- Focus hours over the period
	steps INTEGER NOT NULL -- steps done over the period
);
CREATE TABLE proposals (
	id INTEGER PRIMARY KEY,
	created TEXT NOT NULL,
	title TEXT NOT NULL,
	summary TEXT NOT NULL DEFAULT '',
	ops TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open', -- open, applied, dismissed
	applied TEXT NOT NULL DEFAULT '',    -- the operations applied (JSON list)
	before TEXT NOT NULL DEFAULT ''      -- the plan before Apply, for Undo
);
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`,
	// A single task: a project of one step, created in one go, deleted the
	// day after its step is done.
	`ALTER TABLE projects ADD COLUMN single INTEGER NOT NULL DEFAULT 0;`,
	// Its colour, wherever it is drawn: the kit palette in creation order
	// (palette.Colors, written out so this migration never changes).
	`ALTER TABLE projects ADD COLUMN color TEXT NOT NULL DEFAULT '';
UPDATE projects SET color = CASE (SELECT count(*) FROM projects q WHERE q.id < projects.id) % 10
	WHEN 0 THEN '#eb6f92' WHEN 1 THEN '#f6c177' WHEN 2 THEN '#ebbcba' WHEN 3 THEN '#31748f' WHEN 4 THEN '#9ccfd8'
	WHEN 5 THEN '#c4a7e7' WHEN 6 THEN '#ea9a97' WHEN 7 THEN '#56949f' WHEN 8 THEN '#b4637a' ELSE '#ea9d34' END;`,
	// What waits for a step is looked up by waits_for (the primary key starts with step_id).
	`CREATE INDEX links_waits_for ON links(waits_for);`,
	// A habit's time: 0, 30 or 60 minutes (longer is a weekly project).
	`ALTER TABLE recurrences ADD COLUMN minutes INTEGER NOT NULL DEFAULT 0;`,
	// The steps Ben deleted in the app (one by one, or all at once with
	// Reset), kept for /project: it asks why when one mattered, and learns
	// which steps count. reviewed: a /project of that project has seen it.
	`CREATE TABLE removed_steps (
	id INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
	step_id INTEGER NOT NULL,
	title TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	day TEXT NOT NULL,
	kind TEXT NOT NULL,                 -- deleted, reset
	reviewed INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX removed_steps_project ON removed_steps(project_id);`,
	// An Undo used to put the projects back without their colour: take it
	// back from the latest proposal snapshot that has it.
	`UPDATE projects SET color = coalesce((
	SELECT json_extract(j.value, '$.color') FROM proposals pr, json_each(pr.before, '$.projects') j
	WHERE pr.before <> '' AND json_extract(j.value, '$.id') = projects.id AND coalesce(json_extract(j.value, '$.color'), '') <> ''
	ORDER BY pr.id DESC LIMIT 1), '') WHERE color = '';`,
}

// nextColor is the palette colour after the one of the last project created.
func nextColor(q querier) (string, error) {
	var last string
	err := q.QueryRow(`SELECT color FROM projects ORDER BY id DESC LIMIT 1`).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return palette.Nth(0), nil
	}
	if err != nil {
		return "", err
	}
	return palette.Nth(slices.Index(palette.Colors, last) + 1), nil
}

// Store is safe for concurrent use (one connection serializes everything).
type Store struct {
	db  *sql.DB
	Now func() time.Time
}

// Open opens the database at path, taking over the database of the former
// version of the app if it finds one there (legacy.go).
func Open(path string) (*Store, error) {
	if err := prepareLegacy(path); err != nil {
		return nil, fmt.Errorf("former database: %w", err)
	}
	sqlDB, err := kitstore.Open(path, migrations)
	if err != nil {
		return nil, err
	}
	s := &Store{db: sqlDB, Now: time.Now}
	if err := s.importLegacy(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("import the former database: %w", err)
	}
	return s, nil
}

func (s *Store) DB() *sql.DB   { return s.db }
func (s *Store) Close() error  { return s.db.Close() }
func (s *Store) Ping() error   { return s.db.Ping() }
func (s *Store) today() string { return s.Now().Format(time.DateOnly) }
func (s *Store) stamp() string { return s.Now().Format(time.RFC3339) }

func (s *Store) tx(fn func(tx *sql.Tx) error) error { return kitstore.Tx(s.db, fn) }

// Setting reads a setting ("" when unset).
func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// SetSetting writes a setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// PacePeriodsKey holds the periods tried on the pace chart (Deadlines): a
// JSON list, the same on every device. They never change the plan.
const PacePeriodsKey = "pace_periods"

// PacePeriod is a period where the pace is set by hand (holidays at 2 h/day).
type PacePeriod struct {
	Label string  `json:"label"`
	From  string  `json:"from"`
	To    string  `json:"to"`
	Rate  float64 `json:"rate"`
	Shown bool    `json:"shown"`
}

// PacePeriods lists them, those already over left out.
func (s *Store) PacePeriods() ([]PacePeriod, error) {
	out := []PacePeriod{}
	v, err := s.Setting(PacePeriodsKey)
	if err != nil || v == "" {
		return out, err
	}
	var all []PacePeriod
	if json.Unmarshal([]byte(v), &all) != nil {
		return out, nil
	}
	today := s.today()
	for _, p := range all {
		if p.To >= today {
			out = append(out, p)
		}
	}
	return out, nil
}

// SetPacePeriods replaces the list.
func (s *Store) SetPacePeriods(list []PacePeriod) error {
	if len(list) > 50 {
		return invalid("At most 50 periods")
	}
	for i, p := range list {
		from, err1 := time.Parse(time.DateOnly, p.From)
		to, err2 := time.Parse(time.DateOnly, p.To)
		if err1 != nil || err2 != nil || to.Before(from) {
			return invalid("A period goes from a first day to a last day")
		}
		if p.Rate < 0 || p.Rate > 24 {
			return invalid("A period has 0 to 24 h a day")
		}
		label := strings.TrimSpace(p.Label)
		if len([]rune(label)) > 40 {
			label = string([]rune(label)[:40])
		}
		list[i].Label = label
	}
	if list == nil {
		list = []PacePeriod{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return s.SetSetting(PacePeriodsKey, string(b))
}

// TargetDaysKey holds how many days before its date a project aims to be
// done (5 when unset).
const TargetDaysKey = "target_days"

// DefaultTargetDays is the target when none is set.
const DefaultTargetDays = 5

// TargetDays is how many days before its date a project aims to be done.
func (s *Store) TargetDays() (int, error) {
	v, err := s.Setting(TargetDaysKey)
	if err != nil || v == "" {
		return DefaultTargetDays, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return DefaultTargetDays, nil
	}
	return n, nil
}

// SetTargetDays sets it, from 0 (aim for the date itself) to 60.
func (s *Store) SetTargetDays(n int) error {
	if n < 0 || n > 60 {
		return invalid("The target is 0 to 60 days before the date")
	}
	return s.SetSetting(TargetDaysKey, strconv.Itoa(n))
}

// CalibrationKey holds the calibration lines (free text, one per line).
const CalibrationKey = "calibration"

func checkDate(s string) error {
	if s == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return invalid("Unreadable date %q (YYYY-MM-DD)", s)
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Limits of the text a project or a step holds (the web app's own are lower).
const (
	maxTitle = 300
	maxNote  = 10000
)

// checkLen refuses a text longer than max characters.
func checkLen(what, s string, max int) error {
	if n := utf8.RuneCountInString(s); n > max {
		return invalid("%s is too long (%d characters, at most %d)", what, n, max)
	}
	return nil
}

// checkInput checks the free texts of a project change.
func checkInput(in ProjectInput) error {
	if in.Focus != nil {
		if err := checkLen("The Focus name", clean(*in.Focus), maxTitle); err != nil {
			return err
		}
	}
	if in.Note != nil {
		return checkLen("The note", *in.Note, maxNote)
	}
	return nil
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

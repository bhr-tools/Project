package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// A proposal is what /project (Claude Code, with the whole context of the
// user's computer) sends: a list of operations the user ticks, then applies.
// It is checked when it arrives (a dry run), and again on Apply.

// Ref names a project or a step: its id, or the ref an earlier operation of
// the same proposal gave to what it creates.
type Ref struct {
	ID  int64
	Ref string
}

func (r *Ref) UnmarshalJSON(b []byte) error {
	var n int64
	if err := json.Unmarshal(b, &n); err == nil {
		r.ID = n
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("a reference is an id or a ref string")
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		r.ID = n
	} else {
		r.Ref = s
	}
	return nil
}

func (r Ref) MarshalJSON() ([]byte, error) {
	if r.Ref != "" {
		return json.Marshal(r.Ref)
	}
	return json.Marshal(r.ID)
}

func (r *Ref) set() bool { return r != nil && (r.ID != 0 || r.Ref != "") }

// NewStep is a step an add_steps operation creates.
type NewStep struct {
	Ref       string `json:"ref,omitempty"`
	Title     string `json:"title"`
	Milestone string `json:"milestone,omitempty"`
	WaitsFor  []Ref  `json:"waits_for,omitempty"`
	Note      string `json:"note,omitempty"` // what the step covers, when it is done
	Why       string `json:"why,omitempty"`
}

// Op is one operation of a proposal.
type Op struct {
	Op  string `json:"op"`
	Why string `json:"why,omitempty"`
	Ref string `json:"ref,omitempty"` // add_project: the name later operations use

	Project  *Ref `json:"project,omitempty"`
	Step     *Ref `json:"step,omitempty"`
	After    *Ref `json:"after,omitempty"` // add_steps, move_step: null or absent = at the end (add) / first (move)
	WaitsFor *Ref `json:"waits_for,omitempty"`

	Name      *string   `json:"name,omitempty"`
	Date      *string   `json:"date,omitempty"`
	Weekly    *float64  `json:"weekly,omitempty"`
	Left      *float64  `json:"left,omitempty"`
	Unsplit   *float64  `json:"unsplit,omitempty"`
	Title     *string   `json:"title,omitempty"`
	Milestone *string   `json:"milestone,omitempty"`
	Steps     []NewStep `json:"steps,omitempty"`

	Since     string  `json:"since,omitempty"` // measure
	Hours     float64 `json:"hours,omitempty"`
	StepsDone int     `json:"steps_done,omitempty"`
	FromWork  bool    `json:"from_work,omitempty"` // measure: the hours are those worked since the last measure, counted when applied
	Line      string  `json:"line,omitempty"`      // calibration, close; notebook: the whole text
}

// OpKinds are the operations a proposal may hold.
var OpKinds = []string{"add_project", "update_project", "set_left", "add_steps", "update_step", "remove_step", "move_step",
	"link", "unlink", "measure", "calibration", "close", "done_step", "notebook"}

// Proposal as stored.
type Proposal struct {
	ID      int64    `json:"id"`
	Created string   `json:"created"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Ops     []Op     `json:"ops"`
	Status  string   `json:"status"`
	Applied []int    `json:"applied"`
	Lines   []OpLine `json:"lines"` // the operations in words, for the dialog
}

// OpLine describes an operation for the user.
type OpLine struct {
	Project string `json:"project"` // the project it touches, to group the lines
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Note    string `json:"note,omitempty"`
	Why     string `json:"why"`
	Needs   []int  `json:"needs"` // the operations it cannot go without
}

// normalize gives every new step its own operation, so that each can be
// chosen on its own: the steps of one add_steps follow each other (each
// after the one before, when the first has a place), and get a ref when
// they have none.
func normalize(ops []Op) []Op {
	out := make([]Op, 0, len(ops))
	for i, op := range ops {
		if op.Op != "add_steps" || len(op.Steps) <= 1 {
			out = append(out, op)
			continue
		}
		prev := op.After
		for k, st := range op.Steps {
			if st.Ref == "" {
				st.Ref = fmt.Sprintf("~%d.%d", i+1, k+1)
			}
			one := op
			one.Steps = []NewStep{st}
			one.After = prev
			one.Why = ""
			if k == 0 {
				one.Why = op.Why
			}
			if op.After.set() {
				prev = &Ref{Ref: st.Ref}
			}
			out = append(out, one)
		}
	}
	return out
}

// needs lists, for each operation, the other operations that create what it
// uses. The place of a new step is not a need: without the step before it,
// it goes where that one would have gone.
func needs(ops []Op) [][]int {
	defined := map[string]int{}
	for i, op := range ops {
		if op.Op == "add_project" && op.Ref != "" {
			defined["p:"+op.Ref] = i
		}
		for _, st := range op.Steps {
			if st.Ref != "" {
				defined["s:"+st.Ref] = i
			}
		}
	}
	out := make([][]int, len(ops))
	for i, op := range ops {
		seen := map[int]bool{}
		add := func(kind string, r *Ref) {
			if r == nil || r.Ref == "" {
				return
			}
			if j, ok := defined[kind+r.Ref]; ok && j != i && !seen[j] {
				seen[j] = true
				out[i] = append(out[i], j)
			}
		}
		add("p:", op.Project)
		add("s:", op.Step)
		add("s:", op.WaitsFor)
		if op.Op == "move_step" {
			add("s:", op.After)
		}
		for _, st := range op.Steps {
			for _, w := range st.WaitsFor {
				add("s:", &w)
			}
		}
		if out[i] == nil {
			out[i] = []int{}
		}
	}
	return out
}

// AddProposal checks a proposal (a dry run on the plan as it is) and keeps it.
func (s *Store) AddProposal(title, summary string, ops []Op) (int64, error) {
	title = clean(title)
	if title == "" {
		return 0, invalid("A proposal needs a title")
	}
	if len(ops) == 0 {
		return 0, invalid("A proposal needs at least one operation")
	}
	ops = normalize(ops)
	all := make([]int, len(ops))
	for i := range all {
		all[i] = i
	}
	errDry := errors.New("dry run")
	err := s.edit(func(e *editor) error {
		if err := e.apply(ops, all); err != nil {
			return err
		}
		return errDry
	})
	if !errors.Is(err, errDry) {
		return 0, err
	}
	raw, _ := json.Marshal(ops)
	res, err := s.db.Exec(`INSERT INTO proposals (created, title, summary, ops) VALUES (?, ?, ?, ?)`, s.stamp(), title, strings.TrimSpace(summary), string(raw))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Proposals lists the open proposals (all, with closed ones).
func (s *Store) Proposals(all bool) ([]Proposal, error) {
	q := `SELECT id, created, title, summary, ops, status, applied FROM proposals WHERE status = 'open' ORDER BY id`
	if all {
		q = `SELECT id, created, title, summary, ops, status, applied FROM proposals ORDER BY id DESC LIMIT 20`
	}
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	var list []Proposal
	for rows.Next() {
		var p Proposal
		var ops, applied string
		if err := rows.Scan(&p.ID, &p.Created, &p.Title, &p.Summary, &ops, &p.Status, &applied); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(ops), &p.Ops); err != nil {
			rows.Close()
			return nil, err
		}
		p.Ops = normalize(p.Ops)
		p.Applied = []int{}
		if applied != "" {
			_ = json.Unmarshal([]byte(applied), &p.Applied)
		}
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if list == nil {
		list = []Proposal{}
	}
	plan, err := s.Plan("9999-12-31")
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Lines = describe(plan, list[i].Ops)
	}
	return list, nil
}

func (s *Store) proposal(id int64) (Proposal, error) {
	var p Proposal
	var ops string
	err := s.db.QueryRow(`SELECT id, title, ops, status FROM proposals WHERE id = ?`, id).Scan(&p.ID, &p.Title, &ops, &p.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal([]byte(ops), &p.Ops)
	p.Ops = normalize(p.Ops)
	return p, err
}

// Apply applies the chosen operations of a proposal, all or none, and keeps
// the plan as it was for Undo.
func (s *Store) Apply(id int64, chosen []int) error {
	p, err := s.proposal(id)
	if err != nil {
		return err
	}
	if p.Status != "open" {
		return invalid("This proposal was already %s", p.Status)
	}
	if len(chosen) == 0 {
		return invalid("Nothing chosen")
	}
	for _, i := range chosen {
		if i < 0 || i >= len(p.Ops) {
			return invalid("No operation %d", i+1)
		}
	}
	return s.edit(func(e *editor) error {
		before, err := fullSnapshot(e.q)
		if err != nil {
			return err
		}
		if err := e.apply(p.Ops, chosen); err != nil {
			return err
		}
		b, _ := json.Marshal(before)
		c, _ := json.Marshal(chosen)
		_, err = e.q.Exec(`UPDATE proposals SET status = 'applied', applied = ?, before = ? WHERE id = ?`, string(c), string(b), id)
		return err
	})
}

// Dismiss closes a proposal without applying it.
func (s *Store) Dismiss(id int64) error {
	res, err := s.db.Exec(`UPDATE proposals SET status = 'dismissed' WHERE id = ? AND status = 'open'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// OnlyDoneSteps reports whether a proposal holds nothing but done_step
// operations: the only kind the sessions app may have applied at once.
func OnlyDoneSteps(ops []Op) bool {
	for _, op := range ops {
		if op.Op != "done_step" || op.Step == nil {
			return false
		}
	}
	return len(ops) > 0
}

// AddAndApplyDone records a proposal made only of steps done and applies it
// at once: the sessions app says "finished", the step is checked without a
// visit to Review. applied is false when it could not be applied (the
// proposal then waits in Review as usual). Its "before" snapshot is dropped:
// the plan as it was is of no use hours later (undoing it would erase what
// changed since), and a step checked by mistake is unchecked like any other.
func (s *Store) AddAndApplyDone(title, summary string, ops []Op) (id int64, applied bool, err error) {
	if !OnlyDoneSteps(ops) {
		return 0, false, invalid("Only steps done can be applied at once")
	}
	if id, err = s.AddProposal(title, summary, ops); err != nil {
		return 0, false, err
	}
	all := make([]int, len(ops))
	for i := range all {
		all[i] = i
	}
	if s.Apply(id, all) != nil {
		return id, false, nil
	}
	_, err = s.db.Exec(`UPDATE proposals SET before = '' WHERE id = ?`, id)
	return id, true, err
}

// UndoApply puts the plan back as it was before a proposal was applied, and
// opens the proposal again; a dismissed proposal is only opened again.
func (s *Store) UndoApply(id int64) error {
	return s.tx(func(tx *sql.Tx) error {
		var status, before string
		err := tx.QueryRow(`SELECT status, before FROM proposals WHERE id = ?`, id).Scan(&status, &before)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "dismissed" {
			_, err := tx.Exec(`UPDATE proposals SET status = 'open' WHERE id = ?`, id)
			return err
		}
		if status != "applied" || before == "" {
			return invalid("This proposal was not applied")
		}
		var snap Snapshot
		if err := json.Unmarshal([]byte(before), &snap); err != nil {
			return err
		}
		for _, t := range []string{"removed_steps", "links", "measures", "steps", "projects"} {
			if _, err := tx.Exec(`DELETE FROM ` + t); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM settings WHERE key = ?`, CalibrationKey); err != nil {
			return err
		}
		for _, t := range []struct {
			name string
			rows []map[string]any
		}{{"projects", snap.Projects}, {"steps", snap.Steps}, {"links", snap.Links}, {"measures", snap.Measures}, {"settings", snap.Settings}, {"removed_steps", snap.Removed}} {
			if err := restore(tx, t.name, t.rows); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`UPDATE proposals SET status = 'open', applied = '', before = '' WHERE id = ?`, id)
		return err
	})
}

func fullSnapshot(q querier) (snap Snapshot, err error) {
	if snap.Projects, err = dump(q, `SELECT * FROM projects`); err != nil {
		return
	}
	if snap.Steps, err = dump(q, `SELECT * FROM steps`); err != nil {
		return
	}
	if snap.Links, err = dump(q, `SELECT * FROM links`); err != nil {
		return
	}
	if snap.Measures, err = dump(q, `SELECT * FROM measures`); err != nil {
		return
	}
	if snap.Settings, err = dump(q, `SELECT * FROM settings WHERE key = ?`, CalibrationKey); err != nil {
		return
	}
	snap.Removed, err = dump(q, `SELECT * FROM removed_steps`)
	return
}

// apply runs the chosen operations, in order.
func (e *editor) apply(ops []Op, chosen []int) error {
	picked := map[int]bool{}
	for _, i := range chosen {
		picked[i] = true
	}
	// Which operation defines each ref.
	defined := map[string]int{}
	for i, op := range ops {
		if op.Op == "add_project" && op.Ref != "" {
			defined["p:"+op.Ref] = i
		}
		for _, st := range op.Steps {
			if st.Ref != "" {
				defined["s:"+st.Ref] = i
			}
		}
	}
	projects := map[string]int64{}
	steps := map[string]int64{}
	fail := func(i int, format string, args ...any) error {
		return invalid("Operation %d (%s): %s", i+1, ops[i].Op, fmt.Sprintf(format, args...))
	}
	project := func(i int, r *Ref) (int64, error) {
		if !r.set() {
			return 0, fail(i, "which project?")
		}
		if r.Ref == "" {
			if _, err := e.project(r.ID); err != nil {
				return 0, fail(i, "no project %d", r.ID)
			}
			return r.ID, nil
		}
		if id, ok := projects[r.Ref]; ok {
			return id, nil
		}
		if j, ok := defined["p:"+r.Ref]; ok && !picked[j] {
			return 0, fail(i, "it needs operation %d, not chosen", j+1)
		}
		return 0, fail(i, "unknown project %q", r.Ref)
	}
	step := func(i int, r *Ref) (int64, error) {
		if !r.set() {
			return 0, fail(i, "which step?")
		}
		if r.Ref == "" {
			if _, err := e.step(r.ID); err != nil {
				return 0, fail(i, "no step %d", r.ID)
			}
			return r.ID, nil
		}
		if id, ok := steps[r.Ref]; ok {
			return id, nil
		}
		if j, ok := defined["s:"+r.Ref]; ok && !picked[j] {
			return 0, fail(i, "it needs operation %d, not chosen", j+1)
		}
		return 0, fail(i, "unknown step %q", r.Ref)
	}
	wrap := func(i int, err error) error {
		var v interface{ Error() string }
		if err == nil {
			return nil
		}
		if errors.As(err, &v) {
			return fail(i, "%s", err.Error())
		}
		return err
	}

	for i, op := range ops {
		if !picked[i] {
			continue
		}
		switch op.Op {
		case "add_project":
			id, err := e.addProject(ProjectInput{Name: op.Name, Date: op.Date, Weekly: op.Weekly, Left: op.Left, Unsplit: op.Unsplit})
			if err != nil {
				return wrap(i, err)
			}
			if op.Ref != "" {
				projects[op.Ref] = id
			}
		case "update_project":
			id, err := project(i, op.Project)
			if err != nil {
				return err
			}
			if err := e.updateProject(id, ProjectInput{Name: op.Name, Date: op.Date, Weekly: op.Weekly, Left: op.Left, Unsplit: op.Unsplit}); err != nil {
				return wrap(i, err)
			}
		case "set_left":
			id, err := project(i, op.Project)
			if err != nil {
				return err
			}
			if op.Left == nil && op.Unsplit == nil {
				return fail(i, "left or unsplit is needed")
			}
			if err := e.setLeft(id, op.Left, op.Unsplit); err != nil {
				return wrap(i, err)
			}
			if err := e.reviewed(id); err != nil {
				return err
			}
		case "add_steps":
			pid, err := project(i, op.Project)
			if err != nil {
				return err
			}
			if len(op.Steps) == 0 {
				return fail(i, "no step to add")
			}
			// Each new step is worth what the others are: a set_left after
			// it sets the hours left of the whole project.
			// After a step of this proposal that was not chosen: where that
			// one would have gone.
			at := op.After
			for at.set() && at.Ref != "" {
				j, ok := defined["s:"+at.Ref]
				if !ok || picked[j] || ops[j].Op != "add_steps" {
					break
				}
				at = ops[j].After
			}
			after := int64(0)
			if at.set() {
				if after, err = step(i, at); err != nil {
					return err
				}
			}
			for _, ns := range op.Steps {
				title := ns.Title
				ms := ns.Milestone
				note := ns.Note
				id, err := e.addStep(pid, after, StepInput{Title: &title, Milestone: &ms, Note: &note})
				if err != nil {
					return wrap(i, err)
				}
				if ns.Ref != "" {
					steps[ns.Ref] = id
				}
				after = id
			}
			for _, ns := range op.Steps {
				for _, w := range ns.WaitsFor {
					a := steps[ns.Ref]
					if ns.Ref == "" {
						return fail(i, "a step that waits for another needs a ref")
					}
					b, err := step(i, &w)
					if err != nil {
						return err
					}
					if err := e.link(a, b); err != nil {
						return wrap(i, err)
					}
				}
			}
		case "update_step":
			id, err := step(i, op.Step)
			if err != nil {
				return err
			}
			if err := e.updateStep(id, StepInput{Title: op.Title, Milestone: op.Milestone}); err != nil {
				return wrap(i, err)
			}
		case "remove_step":
			id, err := step(i, op.Step)
			if err != nil {
				return err
			}
			if err := e.deleteStep(id); err != nil {
				return wrap(i, err)
			}
		case "done_step":
			yes := true
			id, err := step(i, op.Step)
			if err != nil {
				return err
			}
			if err := e.updateStep(id, StepInput{Done: &yes}); err != nil {
				return wrap(i, err)
			}
		case "notebook":
			if err := e.setNotebook(op.Line); err != nil {
				return wrap(i, err)
			}
		case "move_step":
			id, err := step(i, op.Step)
			if err != nil {
				return err
			}
			st, _ := e.step(id)
			ids, err := e.order(st.ProjectID)
			if err != nil {
				return err
			}
			ids = append(ids[:indexOf(ids, id)], ids[indexOf(ids, id)+1:]...)
			var before int64
			if len(ids) > 0 {
				before = ids[0] // first
			}
			if op.After.set() {
				a, err := step(i, op.After)
				if err != nil {
					return err
				}
				k := indexOf(ids, a)
				if k < 0 {
					return fail(i, "the step to put it after is in another project")
				}
				before = 0
				if k+1 < len(ids) {
					before = ids[k+1]
				}
			}
			if err := e.moveStep(id, 0, before); err != nil {
				return wrap(i, err)
			}
		case "link", "unlink":
			a, err := step(i, op.Step)
			if err != nil {
				return err
			}
			b, err := step(i, op.WaitsFor)
			if err != nil {
				return err
			}
			if op.Op == "link" {
				err = e.link(a, b)
			} else {
				err = e.unlink(a, b)
			}
			if err != nil {
				return wrap(i, err)
			}
		case "measure":
			id, err := project(i, op.Project)
			if err != nil {
				return err
			}
			if err := e.addMeasure(id, op.Since, op.Hours, op.StepsDone, op.FromWork); err != nil {
				return wrap(i, err)
			}
			if err := e.reviewed(id); err != nil {
				return err
			}
		case "calibration":
			if clean(op.Line) == "" {
				return fail(i, "an empty line")
			}
			if err := e.appendCalibration(op.Line); err != nil {
				return err
			}
		case "close":
			id, err := project(i, op.Project)
			if err != nil {
				return err
			}
			if err := e.appendCalibration(op.Line); err != nil {
				return err
			}
			if err := e.deleteProject(id); err != nil {
				return wrap(i, err)
			}
		default:
			return fail(i, "unknown operation (known: %s)", strings.Join(OpKinds, ", "))
		}
	}
	return nil
}

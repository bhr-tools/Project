// Package engine works out what each project asks for, in hours per day, so
// that the work is spread and nothing is left to the last moment. It never
// says whether a date will be kept: that is the user's business.
//
// A dated project asks for what it has left (its own steps, the steps of
// other projects it waits for, and the work not split yet) divided by the
// days before its date. A weekly project asks for what is left of its hours
// of the week, divided by the days before Sunday: an unlucky week is lost,
// never carried over.
//
// A link (a step waiting for a step of another project) passes the urgency
// upstream: the awaited step gets an inner date, the day it must be done for
// the waiting project to keep its pace, and its project asks for its steps
// up to it divided by the days before that inner date. Inner dates are never
// shown; only their effect is ("pulled up by").
package engine

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// Day is a date, the number of days since 1970-01-01.
type Day int

// ParseDay reads YYYY-MM-DD.
func ParseDay(s string) (Day, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return 0, err
	}
	return Day(t.Unix() / 86400), nil
}

// DayOf is the day of t, in t's location.
func DayOf(t time.Time) Day {
	y, m, d := t.Date()
	return Day(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func (d Day) String() string { return time.Unix(int64(d)*86400, 0).UTC().Format(time.DateOnly) }

// Weekday is 0 for Monday … 6 for Sunday.
func (d Day) Weekday() int { return (int(d) + 3) % 7 } // 1970-01-01 was a Thursday

// WeekStart is the Monday of d's week.
func (d Day) WeekStart() Day { return d - Day(d.Weekday()) }

// Step is one step of a project, in the project's order.
type Step struct {
	ID        int64
	Title     string
	Milestone *Day // this step and the ones before it are due by then
	Done      *Day
	WaitsFor  []int64 // steps of other projects that must be done first
}

// Project is a project with its steps in order.
type Project struct {
	ID        int64
	Name      string
	Date      *Day    // a dated project
	Weekly    float64 // hours a week, for a project without a date (0: none)
	StepHours float64 // what a step is worth (steps are of comparable size)
	Unsplit   float64 // hours not split yet, after the steps
	Over      bool    // past its target: Date is its real date, and it ranks first
	Steps     []Step
}

// Input is what the engine needs.
type Input struct {
	Today    Day
	Projects []Project
}

// Result of a project.
type Result struct {
	ID         int64   `json:"id"`
	Left       float64 `json:"left"`         // hours left: open steps and work not split yet
	Open       int     `json:"open"`         // open steps
	Demand     float64 `json:"demand"`       // hours per day it asks for
	Own        float64 `json:"own"`          // what it asks for its own date or week
	Next       int64   `json:"next"`         // its next step (0: none)
	Blocked    []int64 `json:"blocked"`      // steps the next step still waits for
	PulledBy   int64   `json:"pulled_by"`    // the step of another project that pulls it up (0: none)
	WeekDone   float64 `json:"week_done"`    // weekly: hours done this week
	WeekLeft   float64 `json:"week_left"`    // weekly: hours left this week
	DaysToDate int     `json:"days_to_date"` // dated: days before its date
	Skip       float64 `json:"skip"`         // what it would ask tomorrow if nothing is done today
}

// Output is the engine's answer.
type Output struct {
	Projects  map[int64]*Result `json:"projects"`
	Ranked    []int64           `json:"ranked"`     // projects, most asked first
	Dated     float64           `json:"dated"`      // h/day to keep every date
	Weekly    float64           `json:"weekly"`     // h/day the weekly projects ask
	Total     float64           `json:"total"`      // both
	Through   string            `json:"through"`    // the date that sets Dated
	SkipTotal float64           `json:"skip_total"` // Total tomorrow if nothing is done today
	Due       []Due             `json:"due"`        // the dated work, by the day it is due: the steps of the staircase
}

// Due is the work due on one day (each piece counted once, at the first
// date that needs it), the projects it belongs to, and the dates that make
// it due: a project's date or a milestone. Work another project waits for
// is due with the date of the waiting one.
type Due struct {
	Day      string            `json:"day"`
	Hours    float64           `json:"hours"`
	Projects map[int64]float64 `json:"projects"` // hours of each project
	Marks    []Mark            `json:"marks"`
}

// Mark is a date that falls on a step of the staircase.
type Mark struct {
	Project int64  `json:"project"`
	Kind    string `json:"kind"` // date, milestone
}

const eps = 1e-9

var inf = math.Inf(1)

type node struct {
	p     *Project
	idx   int // index in the project's open steps
	step  *Step
	hours float64
	lf    float64 // latest finish, in days since 1970 (fractional)
	cause int64   // the step of another project that set lf
	own   float64 // latest finish from the project's own dates only
	ownBy string  // what sets own: "date" or "milestone"
}

type proj struct {
	p     *Project
	open  []*node
	rate  float64 // h/day
	own   float64
	lfEnd float64 // when the work not split yet must be done
}

// Compute works out the demand of every project, and what each would ask
// tomorrow if nothing is done today: the same hours over one day less. Two
// projects that ask the same today do not weigh the same: 60 h over 60 days
// barely moves (+0.02 h/day), 3 h over 3 days jumps (+0.5 h/day). The
// ranking puts first the one a skipped day costs the most.
func Compute(in Input) *Output {
	out := compute(in)
	next := compute(Input{Today: in.Today + 1, Projects: in.Projects})
	for id, r := range out.Projects {
		// A week that ends today starts again tomorrow: skipping costs
		// nothing more than the hours lost.
		r.Skip = math.Max(r.Demand, next.Projects[id].Demand)
	}
	out.SkipTotal = math.Max(out.Total, next.Total)
	over := map[int64]bool{}
	date := map[int64]Day{}
	name := map[int64]string{}
	for _, p := range in.Projects {
		over[p.ID], date[p.ID], name[p.ID] = p.Over, dateOr(&p), p.Name
	}
	// Ranking: the projects past their target first, then what a skipped
	// day would make them ask, then what they ask, the nearest date, the name.
	slices.SortStableFunc(out.Ranked, func(a, b int64) int {
		ra, rb := out.Projects[a], out.Projects[b]
		if over[a] != over[b] {
			if over[a] {
				return -1
			}
			return 1
		}
		if math.Abs(ra.Skip-rb.Skip) > 1e-6 {
			return cmp.Compare(rb.Skip, ra.Skip)
		}
		if math.Abs(ra.Demand-rb.Demand) > 1e-6 {
			return cmp.Compare(rb.Demand, ra.Demand)
		}
		return cmp.Or(cmp.Compare(date[a], date[b]), cmp.Compare(name[a], name[b]))
	})
	return out
}

func compute(in Input) *Output {
	today := float64(in.Today)
	nodes := map[int64]*node{}
	projs := map[int64]*proj{}
	var order []*proj
	for i := range in.Projects {
		p := &in.Projects[i]
		pr := &proj{p: p, lfEnd: inf}
		if p.Date != nil {
			pr.lfEnd = float64(*p.Date)
		}
		for j := range p.Steps {
			s := &p.Steps[j]
			if s.Done != nil {
				continue
			}
			n := &node{p: p, idx: len(pr.open), step: s, hours: p.StepHours, lf: inf, own: inf}
			pr.open = append(pr.open, n)
			nodes[s.ID] = n
		}
		projs[p.ID] = pr
		order = append(order, pr)
	}

	// Own latest finishes: the date, then the milestones (a milestone holds
	// for its step and the ones before it).
	for _, pr := range order {
		cur, by := pr.lfEnd, "date"
		for i := len(pr.open) - 1; i >= 0; i-- {
			n := pr.open[i]
			if m := n.step.Milestone; m != nil && float64(*m) < cur {
				cur, by = float64(*m), "milestone"
			}
			n.own, n.ownBy = cur, by
		}
	}

	// Own rate.
	out := &Output{Projects: map[int64]*Result{}}
	for _, pr := range order {
		p := pr.p
		r := &Result{ID: p.ID, Open: len(pr.open), Blocked: []int64{}}
		r.Left = float64(len(pr.open))*p.StepHours + p.Unsplit
		switch {
		case p.Date != nil:
			days := days(float64(*p.Date), today)
			r.DaysToDate = int(float64(*p.Date) - today)
			pr.own = (r.Left + upstream(pr, nodes)) / days
			// A milestone may ask more than the date.
			pr.own = math.Max(pr.own, segments(pr, today, func(n *node) float64 { return n.own }))
		case p.Weekly > 0:
			for _, s := range p.Steps {
				if s.Done != nil && *s.Done >= in.Today.WeekStart() && *s.Done <= in.Today {
					r.WeekDone += p.StepHours
				}
			}
			r.WeekLeft = math.Max(0, p.Weekly-r.WeekDone)
			if r.Left < r.WeekLeft {
				r.WeekLeft = r.Left
			}
			pr.own = r.WeekLeft / float64(7-in.Today.Weekday())
			pr.own = math.Max(pr.own, segments(pr, today, func(n *node) float64 { return n.own }))
		default:
			pr.own = segments(pr, today, func(n *node) float64 { return n.own })
		}
		pr.rate = pr.own
		r.Own = pr.own
		out.Projects[p.ID] = r
	}

	// Pass the urgency upstream until nothing changes.
	for iter := 0; iter < 4*len(order)+4; iter++ {
		for _, n := range nodes {
			n.lf, n.cause = n.own, 0
		}
		changed := false
		// Backward along each chain, then across links, repeated so that a
		// cascade goes through.
		for pass := 0; pass < len(order)+1; pass++ {
			moved := false
			for _, pr := range order {
				if backward(pr) {
					moved = true
				}
			}
			for _, n := range nodes {
				pr := projs[n.p.ID]
				ls := n.lf
				if pr.rate > eps && !math.IsInf(ls, 1) {
					ls -= n.hours / pr.rate
				}
				for _, w := range n.step.WaitsFor {
					b := nodes[w]
					if b == nil || b.p.ID == n.p.ID {
						continue
					}
					if ls < b.lf-eps {
						b.lf = ls
						b.cause = n.step.ID
						if n.cause != 0 && n.lf < n.own-eps {
							b.cause = n.cause // the origin of a cascade
						}
						moved = true
					}
				}
			}
			if !moved {
				break
			}
		}
		for _, pr := range order {
			rate := math.Max(pr.own, segments(pr, today, func(n *node) float64 { return n.lf }))
			if math.Abs(rate-pr.rate) > 1e-6 {
				pr.rate = rate
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	for _, pr := range order {
		r := out.Projects[pr.p.ID]
		r.Demand = pr.rate
		if pr.rate > pr.own+1e-6 {
			r.PulledBy = pullCause(pr, today)
		}
		if len(pr.open) > 0 {
			next := pr.open[0]
			r.Next = next.step.ID
			for _, w := range next.step.WaitsFor {
				if nodes[w] != nil {
					r.Blocked = append(r.Blocked, w)
				}
			}
		}
	}

	// Ranked here in input order; Compute sorts it.
	for _, pr := range order {
		out.Ranked = append(out.Ranked, pr.p.ID)
	}

	out.Dated, out.Through, out.Due = totalDated(order, nodes, today)
	for _, pr := range order {
		if pr.p.Date == nil && pr.p.Weekly > 0 {
			out.Weekly += pr.own
		}
	}
	out.Total = out.Dated + out.Weekly
	return out
}

func dateOr(p *Project) Day {
	if p.Date != nil {
		return *p.Date
	}
	return Day(math.MaxInt32)
}

// days before a finish, at least one: what is due today or late is asked
// for today.
func days(finish, today float64) float64 {
	return math.Max(1, finish-today)
}

// backward sets the latest finishes along a project's chain from its end:
// a step must be done in time for the one after it at the project's rate.
func backward(pr *proj) bool {
	moved := false
	cur := inf
	if pr.rate > eps && !math.IsInf(pr.lfEnd, 1) {
		cur = pr.lfEnd - pr.p.Unsplit/pr.rate
	} else {
		cur = pr.lfEnd
	}
	var cause int64
	for i := len(pr.open) - 1; i >= 0; i-- {
		n := pr.open[i]
		if cur < n.lf-eps {
			n.lf = cur
			n.cause = cause
			moved = true
		}
		cur, cause = n.lf, n.cause
		if pr.rate > eps && !math.IsInf(cur, 1) {
			cur -= n.hours / pr.rate
		}
	}
	return moved
}

// segments is the most a project asks for to finish its steps in time: for
// each step with a finish, the work up to it divided by the days before.
func segments(pr *proj, today float64, finish func(*node) float64) float64 {
	best, work := 0.0, 0.0
	for _, n := range pr.open {
		work += n.hours
		if f := finish(n); !math.IsInf(f, 1) {
			best = math.Max(best, work/days(f, today))
		}
	}
	return best
}

// pullCause is the step of another project behind the segment that asks
// the most.
func pullCause(pr *proj, today float64) int64 {
	best, work := 0.0, 0.0
	var cause int64
	for _, n := range pr.open {
		work += n.hours
		if !math.IsInf(n.lf, 1) && n.cause != 0 {
			if d := work / days(n.lf, today); d > best {
				best, cause = d, n.cause
			}
		}
	}
	return cause
}

// upstream is the work of other projects that a project's open steps wait
// for, directly or through other links: the awaited steps and the open
// steps before them in their projects.
func upstream(pr *proj, nodes map[int64]*node) float64 {
	seen := map[int64]bool{}
	var total float64
	var visit func(n *node)
	visit = func(n *node) {
		for _, w := range n.step.WaitsFor {
			b := nodes[w]
			if b == nil || b.p.ID == pr.p.ID {
				continue
			}
			for _, m := range chainTo(b, nodes) {
				if !seen[m.step.ID] {
					seen[m.step.ID] = true
					total += m.hours
					visit(m)
				}
			}
		}
	}
	for _, n := range pr.open {
		visit(n)
	}
	return total
}

// chainTo is the open steps of b's project up to b, b included.
func chainTo(b *node, nodes map[int64]*node) []*node {
	var list []*node
	for _, s := range b.p.Steps {
		if n := nodes[s.ID]; n != nil {
			list = append(list, n)
			if s.ID == b.step.ID {
				break
			}
		}
	}
	return list
}

// totalDated is what keeping every date asks for, each piece of work counted
// once: for each date, the work due by it (with what it waits for) divided
// by the days before it; the largest wins. It also gives the work due on
// each day, for the staircase of the Deadlines view.
func totalDated(order []*proj, nodes map[int64]*node, today float64) (float64, string, []Due) {
	type piece struct {
		due     float64
		hours   float64
		project int64
		mark    Mark
	}
	due := map[int64]float64{}
	src := map[int64]Mark{}
	var pieces []piece
	for _, pr := range order {
		for _, n := range pr.open {
			if !math.IsInf(n.own, 1) {
				due[n.step.ID] = n.own
				src[n.step.ID] = Mark{Project: pr.p.ID, Kind: n.ownBy}
			}
		}
	}
	// What a dated step waits for is due by then too.
	for changed := true; changed; {
		changed = false
		for id, d := range due {
			n := nodes[id]
			for _, w := range n.step.WaitsFor {
				b := nodes[w]
				if b == nil {
					continue
				}
				for _, m := range chainTo(b, nodes) {
					if cur, ok := due[m.step.ID]; !ok || d < cur-eps {
						due[m.step.ID] = d
						src[m.step.ID] = src[id]
						changed = true
					}
				}
			}
		}
	}
	for id, d := range due {
		pieces = append(pieces, piece{d, nodes[id].hours, nodes[id].p.ID, src[id]})
	}
	for _, pr := range order {
		if pr.p.Date != nil && pr.p.Unsplit > 0 {
			pieces = append(pieces, piece{float64(*pr.p.Date), pr.p.Unsplit, pr.p.ID, Mark{Project: pr.p.ID, Kind: "date"}})
		}
	}
	// By day, then a stable order of the marks (the map above is not ordered).
	slices.SortFunc(pieces, func(a, b piece) int {
		return cmp.Or(cmp.Compare(a.due, b.due), cmp.Compare(a.mark.Kind, b.mark.Kind), cmp.Compare(a.mark.Project, b.mark.Project))
	})
	best, work := 0.0, 0.0
	through := ""
	var byDay []Due
	for i, pc := range pieces {
		work += pc.hours
		// What is due today or before is due today.
		day := Day(int(math.Max(pc.due, today))).String()
		if len(byDay) == 0 || byDay[len(byDay)-1].Day != day {
			byDay = append(byDay, Due{Day: day, Projects: map[int64]float64{}})
		}
		last := &byDay[len(byDay)-1]
		last.Hours += pc.hours
		last.Projects[pc.project] += pc.hours
		if !slices.Contains(last.Marks, pc.mark) {
			last.Marks = append(last.Marks, pc.mark)
		}
		if i+1 < len(pieces) && pieces[i+1].due == pc.due {
			continue
		}
		if d := work / days(pc.due, today); d > best {
			best = d
			through = Day(int(pc.due)).String()
		}
	}
	return best, through, byDay
}

package db

import (
	"fmt"
	"strings"
)

// describe puts a proposal's operations in words, with the names of the
// projects and steps they touch (the user never sees an id).
func describe(plan *Plan, ops []Op) []OpLine {
	projects := map[int64]string{}
	steps := map[int64]string{}
	stepProject := map[int64]string{}
	for _, p := range plan.Projects {
		projects[p.ID] = p.Name
		for _, s := range p.Steps {
			steps[s.ID] = s.Title
			stepProject[s.ID] = p.Name
		}
	}
	newProjects := map[string]string{}
	newSteps := map[string]string{}
	for _, op := range ops {
		if op.Op == "add_project" && op.Ref != "" && op.Name != nil {
			newProjects[op.Ref] = *op.Name
		}
		for _, s := range op.Steps {
			if s.Ref != "" {
				newSteps[s.Ref] = s.Title
			}
		}
	}
	pname := func(r *Ref) string {
		if !r.set() {
			return "?"
		}
		if r.Ref != "" {
			return newProjects[r.Ref]
		}
		if n, ok := projects[r.ID]; ok {
			return n
		}
		return "a project that no longer exists"
	}
	sname := func(r *Ref, withProject bool) string {
		if !r.set() {
			return "?"
		}
		if r.Ref != "" {
			return "“" + newSteps[r.Ref] + "”"
		}
		t, ok := steps[r.ID]
		if !ok {
			return "a step that no longer exists"
		}
		if withProject {
			return stepProject[r.ID] + " · “" + t + "”"
		}
		return "“" + t + "”"
	}
	hours := func(x float64) string {
		return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", x), "0"), ".") + " h"
	}

	need := needs(ops)
	stepOwner := func(r *Ref) string {
		if r.set() && r.Ref == "" {
			return stepProject[r.ID]
		}
		for _, op := range ops {
			for _, st := range op.Steps {
				if r.set() && st.Ref == r.Ref {
					return pname(op.Project)
				}
			}
		}
		return ""
	}
	lines := make([]OpLine, len(ops))
	for i, op := range ops {
		l := OpLine{Why: op.Why, Needs: need[i]}
		switch op.Op {
		case "add_project":
			l.Kind = "New project"
			var parts []string
			if op.Name != nil {
				parts = append(parts, *op.Name)
			}
			if op.Date != nil && *op.Date != "" {
				parts = append(parts, "due "+*op.Date)
			}
			if op.Weekly != nil && *op.Weekly > 0 {
				parts = append(parts, hours(*op.Weekly)+" a week")
			}
			if op.Left != nil {
				parts = append(parts, "≈ "+hours(*op.Left)+" left")
			}
			l.Text = strings.Join(parts, " · ")
		case "update_project":
			l.Kind = "Project"
			var parts []string
			if op.Name != nil {
				parts = append(parts, "renamed “"+*op.Name+"”")
			}
			if op.Date != nil {
				if *op.Date == "" {
					parts = append(parts, "no date")
				} else {
					parts = append(parts, "due "+*op.Date)
				}
			}
			if op.Weekly != nil {
				parts = append(parts, hours(*op.Weekly)+" a week")
			}
			l.Project = pname(op.Project)
			l.Text = strings.Join(parts, ", ")
		case "set_left":
			l.Kind = "Left"
			l.Project = pname(op.Project)
			var cur *Project
			if op.Project.set() && op.Project.Ref == "" {
				for k := range plan.Projects {
					if plan.Projects[k].ID == op.Project.ID {
						cur = &plan.Projects[k]
					}
				}
			}
			var parts []string
			if op.Left != nil {
				t := "≈ " + hours(*op.Left) + " left"
				if cur != nil {
					open := 0
					for _, s := range cur.Steps {
						if s.Done == "" {
							open++
						}
					}
					t = "≈ " + hours(float64(open)*cur.StepHours+cur.Unsplit) + " → " + t
				}
				parts = append(parts, t)
			}
			if op.Unsplit != nil {
				t := "≈ " + hours(*op.Unsplit) + " not split yet"
				if cur != nil {
					t = "≈ " + hours(cur.Unsplit) + " → " + t
				}
				parts = append(parts, t)
			}
			l.Text = strings.Join(parts, " · ")
		case "add_steps":
			l.Kind = "New step"
			l.Project = pname(op.Project)
			var titles []string
			for _, st := range op.Steps {
				t := st.Title
				if st.Milestone != "" {
					t += " · milestone " + st.Milestone
				}
				for _, w := range st.WaitsFor {
					t += " · waits for " + sname(&w, true)
				}
				titles = append(titles, t)
				if st.Note != "" {
					l.Note = st.Note
				}
				if st.Why != "" {
					l.Why = st.Why
				}
			}
			l.Text = strings.Join(titles, " · ")
			if op.After.set() && (op.After.Ref == "" || !strings.HasPrefix(op.After.Ref, "~")) {
				l.Text += " (after " + sname(op.After, false) + ")"
			}
		case "update_step":
			l.Kind = "Step"
			var parts []string
			if op.Title != nil {
				parts = append(parts, "renamed “"+*op.Title+"”")
			}
			if op.Milestone != nil {
				if *op.Milestone == "" {
					parts = append(parts, "no milestone")
				} else {
					parts = append(parts, "milestone "+*op.Milestone)
				}
			}
			l.Project = stepOwner(op.Step)
			l.Text = sname(op.Step, false) + ": " + strings.Join(parts, ", ")
		case "remove_step":
			l.Kind = "Remove"
			l.Project = stepOwner(op.Step)
			l.Text = sname(op.Step, false)
		case "move_step":
			l.Kind = "Move"
			l.Project = stepOwner(op.Step)
			where := "first"
			if op.After.set() {
				where = "after " + sname(op.After, false)
			}
			l.Text = sname(op.Step, false) + " " + where
		case "link":
			l.Kind = "Link"
			l.Project = stepOwner(op.Step)
			l.Text = sname(op.Step, false) + " waits for " + sname(op.WaitsFor, true)
		case "unlink":
			l.Kind = "Unlink"
			l.Project = stepOwner(op.Step)
			l.Text = sname(op.Step, false) + " no longer waits for " + sname(op.WaitsFor, true)
		case "measure":
			l.Kind = "Measure"
			per := ""
			if op.StepsDone > 0 {
				per = fmt.Sprintf(": ≈ %s per step", hours(op.Hours/float64(op.StepsDone)))
			}
			l.Project = pname(op.Project)
			if op.FromWork {
				// The hours are counted when the proposal is applied: what is worked while it waits is included.
				l.Text = fmt.Sprintf("Hours worked since the last measure, counted when applied; %d steps done", op.StepsDone)
				break
			}
			l.Text = fmt.Sprintf("Since %s: %s worked, %d steps done%s", op.Since, hours(op.Hours), op.StepsDone, per)
		case "calibration":
			l.Kind = "Calibration"
			l.Text = op.Line
		case "done_step":
			l.Kind = "Done"
			l.Project = stepOwner(op.Step)
			l.Text = sname(op.Step, false)
		case "notebook":
			// For Claude only: not shown.
			l.Kind = "Notebook"
			l.Text = "Claude's notebook updated"
		case "close":
			l.Kind = "Close"
			l.Project = pname(op.Project)
			l.Text = "Delete it and keep its calibration line"
			l.Note = op.Line
		default:
			l.Kind = op.Op
		}
		lines[i] = l
	}
	return lines
}

package cess

import (
	"fmt"
	"sort"
)

// Deadline is one dated thing to do, across every project.
type Deadline struct {
	ProjectID string `json:"projectId"`
	Project   string `json:"project"`
	What      string `json:"what"`
	Rule      string `json:"rule"`
	DueOn     Date   `json:"dueOn"`
	Days      int    `json:"days"` // days from as-of to due; negative when past
	Amount    int64  `json:"amount,omitempty"`
	Status    string `json:"status"` // overdue, soon, later, undated, done
	Done      string `json:"done,omitempty"`
	Optional  bool   `json:"optional,omitempty"`
}

// Alerts lists every deadline on a day, worst first. A deadline whose start
// date is not recorded is listed as undated, never left out.
func (r *Register) Alerts(asOf Date) []Deadline {
	fig := r.Figures
	out := []Deadline{}
	add := func(p Project, what, rule string, due Date, amount int64, done string, optional bool) {
		d := Deadline{ProjectID: p.ID, Project: p.Name, What: what, Rule: rule, DueOn: due, Amount: amount, Done: done, Optional: optional}
		switch {
		case done != "":
			d.Status = "done"
		case due.Zero():
			d.Status = "undated"
		default:
			d.Days = DaysBetween(asOf, due)
			switch {
			case d.Days < 0:
				d.Status = "overdue"
			case d.Days <= fig.AlertDays:
				d.Status = "soon"
			default:
				d.Status = "later"
			}
		}
		out = append(out, d)
	}
	filed := func(pos Position, form string, after Date) string {
		if on, ok := pos.Filed[form]; ok && (after.Zero() || !on.Before(after)) {
			return fmt.Sprintf("marked filed on %s", on)
		}
		return ""
	}
	for _, p := range r.Projects {
		pos, err := r.Position(p.ID, asOf)
		if err != nil {
			continue
		}
		// Form XV: within the period of commencement or of paying cess,
		// whichever came first, since either starts the clock.
		start := Date{}
		if pos.Facts != nil {
			start = pos.Facts.Commenced
		}
		for _, pay := range pos.Payments {
			if start.Zero() || pay.On.Before(start) {
				start = pay.On
			}
		}
		xv := Date{}
		if !start.Zero() {
			xv = AddDays(start, fig.XVDays)
		}
		add(p, fmt.Sprintf("File %s, information about the work, with the assessing officer", fig.FormXV),
			fmt.Sprintf("rule 41(1)(a): within %d days of commencement or of paying cess, whichever came first", fig.XVDays), xv, 0, filed(pos, "XV", Date{}), false)

		for _, d := range pos.Dues {
			done := ""
			if d.Status == "paid" {
				done = "paid"
			}
			add(p, "Pay: "+d.Label, "rule 41(2) and s. 103(1); interest under rule 42(2) runs from the due date", d.DueOn, d.Outstanding, done, false)
		}
		for _, pay := range pos.Payments {
			if pay.How != HowDeducted {
				continue
			}
			done := ""
			if !pay.ProofOn.Zero() {
				done = fmt.Sprintf("deposit proof %s of %s", pay.ProofRef, pay.ProofOn)
			}
			add(p, fmt.Sprintf("Get the client's proof that the cess deducted from bill %s (%s) reached the Board", pay.Bill, pay.Ref),
				fmt.Sprintf("rule 41(2)(d): the client deposits within %d days of deducting", fig.DepositDays), pay.DepositBy, pay.Amount, done, false)
		}
		if !pos.Stopped.Zero() {
			add(p, fmt.Sprintf("File %s, notice of stoppage or reduction", fig.FormXVII),
				fmt.Sprintf("rule 41(2)(e): within %d days of the stoppage or reduction", fig.XVIIDays), AddDays(pos.Stopped, fig.XVIIDays), 0, filed(pos, "XVII", pos.Stopped), false)
		}
		if !pos.Completed.Zero() {
			add(p, fmt.Sprintf("File %s, the completion return", fig.FormXVIII),
				fmt.Sprintf("rule 41(2)(f): within %d days of completion", fig.XVIIIDays), AddDays(pos.Completed, fig.XVIIIDays), 0, filed(pos, "XVIII", pos.Completed), false)
		}
		if pos.Order != nil {
			add(p, fmt.Sprintf("Appeal in %s, only if you dispute order %s", fig.FormXIX, pos.Order.Ref),
				fmt.Sprintf("rule 44(1): within %d days of receiving the order", fig.AppealDays), AddDays(pos.Order.On, fig.AppealDays), 0, filed(pos, "XIX", pos.Order.On), true)
		}
	}
	none := Project{Name: "Worker register"}
	for _, w := range r.Workers(asOf) {
		if w.BoardReg == "" && w.LeftOn.Zero() && w.Meets {
			add(none, fmt.Sprintf("Register %s (%s) with the State Building Workers' Welfare Board", w.Name, w.Trade),
				"s. 106 of the Code: the figures you typed meet every condition", Date{}, 0, "", false)
		}
	}
	rank := map[string]int{"overdue": 0, "undated": 1, "soon": 2, "later": 3, "done": 4}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Status] != rank[out[j].Status] {
			return rank[out[i].Status] < rank[out[j].Status]
		}
		if out[i].Optional != out[j].Optional {
			return !out[i].Optional
		}
		return out[i].DueOn.Before(out[j].DueOn)
	})
	return out
}

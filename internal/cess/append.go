package cess

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const maxText = 300

// Append checks a new entry against the log as it stands and adds it. The
// caller fills the kind's fields; Seq, RecordedAt and the figure snapshots are
// set here. today is the employer's day, used to refuse an event dated in the
// future; now is the recording time stamped on the entry.
func (r *Register) Append(in Entry, today Date, now time.Time) (Entry, error) {
	// A worker, or the withdrawal of one, belongs to the register, not a project.
	if in.Kind != KindWorker && !(in.Kind == KindWithdraw && in.Project == "") {
		if _, ok := r.Project(in.Project); !ok {
			return Entry{}, fmt.Errorf("there is no project %q", in.Project)
		}
	} else {
		in.Project = ""
	}
	in.Ref, in.Note, in.RatesBasis, in.Engineer = strings.TrimSpace(in.Ref), strings.TrimSpace(in.Note), strings.TrimSpace(in.RatesBasis), strings.TrimSpace(in.Engineer)
	for _, t := range []string{in.Ref, in.Note, in.RatesBasis, in.Engineer} {
		if len(t) > maxText {
			return Entry{}, errors.New("a reference, note or name is too long")
		}
	}
	for _, a := range []int64{in.Amount, in.Cost, in.Land, in.Compensation, in.Excluded} {
		if a < 0 || a > MaxAmount {
			return Entry{}, errors.New("an amount is out of range")
		}
	}
	effective := r.Effective(in.Project)
	find := func(root int) (Entry, bool) {
		for _, e := range effective {
			if r.Root(e.Seq) == root {
				return e, true
			}
		}
		return Entry{}, false
	}
	if in.Supersedes != 0 {
		if in.Kind == KindWithdraw {
			return Entry{}, errors.New("a withdrawal cannot itself be corrected")
		}
		old, ok := find(r.Root(in.Supersedes))
		if !ok || old.Seq != in.Supersedes {
			return Entry{}, fmt.Errorf("entry #%d is not a counted entry here: correct the latest version of it", in.Supersedes)
		}
		if old.Kind != in.Kind {
			return Entry{}, fmt.Errorf("entry #%d is a %s, not a %s", in.Supersedes, old.Kind, in.Kind)
		}
	}
	self := 0
	if in.Supersedes != 0 {
		self = r.Root(in.Supersedes)
	}
	others := func(k Kind) []Entry {
		var out []Entry
		for _, e := range effective {
			if e.Kind == k && r.Root(e.Seq) != self {
				out = append(out, e)
			}
		}
		return out
	}
	notFuture := func(d Date, what string) error {
		if d.Zero() {
			return fmt.Errorf("give the %s", what)
		}
		if d.After(today) {
			return fmt.Errorf("the %s %s is after today (%s): record it once it has happened", what, d, today)
		}
		return nil
	}
	needFigures := func() error {
		if !r.Figures.Confirmed {
			return errors.New("confirm the figures for your State first (Figures tab): the cess and interest worked out here depend on them, and the central defaults may not be your State's")
		}
		return nil
	}
	facts := func() *Facts {
		for _, e := range effective {
			if e.Kind == KindFacts {
				return e.Facts
			}
		}
		return nil
	}

	entry := Entry{Seq: len(r.Entries) + 1, RecordedAt: now.UTC().Truncate(time.Second), Project: in.Project, Kind: in.Kind,
		Supersedes: in.Supersedes, Ref: in.Ref, Note: in.Note}

	switch in.Kind {
	case KindFacts:
		if in.Facts == nil {
			return Entry{}, errors.New("no facts about the work were given")
		}
		f := *in.Facts
		f.Nature, f.Area = strings.TrimSpace(f.Nature), strings.TrimSpace(f.Area)
		if f.Route != RouteAdvance && f.Route != RouteDeducted {
			return Entry{}, errors.New("say how the cess is collected: paid in advance by you, or deducted from bills by a government or PSU client")
		}
		if f.DurationMonths < 0 || f.DurationMonths > 600 || f.MaxWorkers < 0 || f.MaxWorkers > 1_000_000 {
			return Entry{}, errors.New("the duration or the worker count is out of range")
		}
		if len(f.Nature) > maxText || len(f.Area) > maxText {
			return Entry{}, errors.New("the nature of work or area is too long")
		}
		if len(others(KindFacts)) > 0 {
			return Entry{}, errors.New("the facts of this work are already recorded: correct that entry instead")
		}
		entry.Facts, entry.On = &f, today

	case KindEstimate:
		if err := needFigures(); err != nil {
			return Entry{}, err
		}
		if in.Cost <= 0 {
			return Entry{}, errors.New("give the total estimated cost of construction")
		}
		if in.Land+in.Compensation > in.Cost {
			return Entry{}, fmt.Errorf("the land cost and compensation (%s) are more than the total cost (%s): check the figures", FormatAmount(in.Land+in.Compensation), FormatAmount(in.Cost))
		}
		if in.Year < 0 || in.Year > 20 {
			return Entry{}, errors.New("the year must be 0 (the whole project) or 1 to 20")
		}
		if in.DueOn.Zero() {
			return Entry{}, errors.New("give the date this cess is due: rule 41(2)(a) asks for it in advance, at approval or before the work begins")
		}
		for _, e := range others(KindEstimate) {
			if e.Year == in.Year {
				return Entry{}, fmt.Errorf("entry #%d is already the self-assessment for the %s: correct it instead", e.Seq, yearLabel(e.Year))
			}
			if (e.Year == 0) != (in.Year == 0) {
				return Entry{}, errors.New("a whole-project self-assessment and year-by-year ones cannot both count: correct or withdraw one")
			}
		}
		entry.Year, entry.Cost, entry.Land, entry.Compensation = in.Year, in.Cost, in.Land, in.Compensation
		entry.RatesBasis, entry.Engineer, entry.DueOn, entry.On = in.RatesBasis, in.Engineer, in.DueOn, today
		if !in.On.Zero() {
			if err := notFuture(in.On, "self-assessment date"); err != nil {
				return Entry{}, err
			}
			entry.On = in.On
		}
		entry.CessBP, entry.InterestBP = r.Figures.CessBP, r.Figures.InterestBP

	case KindBill:
		if err := needFigures(); err != nil {
			return Entry{}, err
		}
		if in.Ref == "" {
			return Entry{}, errors.New("give the bill number")
		}
		if err := notFuture(in.On, "bill date"); err != nil {
			return Entry{}, err
		}
		if in.Amount <= 0 {
			return Entry{}, errors.New("give the value of work in the bill")
		}
		if in.Excluded > in.Amount {
			return Entry{}, errors.New("the land and compensation left out are more than the bill's work value")
		}
		for _, e := range others(KindBill) {
			if Fold(e.Ref) == Fold(in.Ref) {
				return Entry{}, fmt.Errorf("bill %q is already recorded as %q (entry #%d): correct that entry instead of adding it twice", in.Ref, e.Ref, e.Seq)
			}
		}
		entry.On, entry.Amount, entry.Excluded = in.On, in.Amount, in.Excluded
		entry.CessBP = r.Figures.CessBP

	case KindPayment:
		if err := notFuture(in.On, "payment date"); err != nil {
			return Entry{}, err
		}
		if in.Amount <= 0 {
			return Entry{}, errors.New("give the amount")
		}
		if in.Ref == "" {
			return Entry{}, errors.New("give the challan, receipt or transaction reference (for a deduction, the bill payment advice)")
		}
		switch in.How {
		case HowPaid, HowInterest:
			in.Target = 0
		case HowDeducted:
			bill, ok := find(in.Target)
			if !ok || bill.Kind != KindBill {
				return Entry{}, errors.New("say which recorded bill the client deducted the cess from")
			}
			if in.On.Before(bill.On) {
				return Entry{}, fmt.Errorf("the deduction on %s is before the bill's own date, %s", in.On, bill.On)
			}
		default:
			return Entry{}, errors.New("say whether you paid cess, the client deducted it from a bill, or you paid interest")
		}
		entry.On, entry.Amount, entry.How, entry.Target = in.On, in.Amount, in.How, in.Target

	case KindProof:
		pay, ok := find(in.Target)
		if !ok || pay.Kind != KindPayment || pay.How != HowDeducted {
			return Entry{}, errors.New("a deposit proof belongs to a recorded deduction by the client")
		}
		for _, e := range others(KindProof) {
			if e.Target == in.Target {
				return Entry{}, fmt.Errorf("entry #%d already records the deposit proof for that deduction: correct it instead", e.Seq)
			}
		}
		if err := notFuture(in.On, "deposit date"); err != nil {
			return Entry{}, err
		}
		if in.On.Before(pay.On) {
			return Entry{}, errors.New("the client cannot have deposited the cess before deducting it")
		}
		if in.Ref == "" {
			return Entry{}, errors.New("give the Board's receipt or the client's deposit reference")
		}
		entry.On, entry.Target = in.On, in.Target

	case KindStoppage, KindCompletion:
		what := map[Kind]string{KindStoppage: "stoppage or reduction date", KindCompletion: "completion date"}[in.Kind]
		if err := notFuture(in.On, what); err != nil {
			return Entry{}, err
		}
		if f := facts(); f != nil && !f.Commenced.Zero() && in.On.Before(f.Commenced) {
			return Entry{}, fmt.Errorf("the %s %s is before the work commenced on %s", what, in.On, f.Commenced)
		}
		if in.Kind == KindStoppage && in.Note == "" {
			return Entry{}, errors.New("say what stopped or was reduced")
		}
		if len(others(in.Kind)) > 0 {
			return Entry{}, fmt.Errorf("a %s is already recorded: correct that entry instead", what)
		}
		entry.On = in.On

	case KindOrder:
		if err := needFigures(); err != nil {
			return Entry{}, err
		}
		if err := notFuture(in.On, "date you received the order"); err != nil {
			return Entry{}, err
		}
		if in.Ref == "" {
			return Entry{}, errors.New("give the order's number")
		}
		if in.DueOn.Zero() {
			return Entry{}, errors.New("give the date the order says the cess must be paid by")
		}
		if len(others(KindOrder)) > 0 {
			return Entry{}, errors.New("an assessment order is already recorded: a revised or appellate order replaces it as a correction")
		}
		entry.On, entry.Amount, entry.DueOn = in.On, in.Amount, in.DueOn
		entry.InterestBP = r.Figures.InterestBP

	case KindFiled:
		ok := false
		for _, f := range Forms {
			ok = ok || f == in.Form
		}
		if !ok {
			return Entry{}, fmt.Errorf("%q is not one of the forms XV to XIX", in.Form)
		}
		if err := notFuture(in.On, "filing date"); err != nil {
			return Entry{}, err
		}
		need := map[string]Kind{"XVII": KindStoppage, "XVIII": KindCompletion, "XIX": KindOrder}[in.Form]
		if need != "" && len(others(need)) == 0 {
			return Entry{}, fmt.Errorf("record the %s first: %s follows it", need, r.Figures.Label(in.Form))
		}
		entry.On, entry.Form = in.On, in.Form

	case KindWorker:
		if in.Worker == nil {
			return Entry{}, errors.New("no worker details were given")
		}
		typed := *in.Worker
		if in.Supersedes != 0 && strings.TrimSpace(typed.Aadhaar) == "" {
			// The page never holds the full number, so a correction that leaves it empty keeps the one recorded.
			old, _ := find(r.Root(in.Supersedes))
			typed.Aadhaar = old.Worker.Aadhaar
		}
		w, err := cleanWorker(typed, today)
		if err != nil {
			return Entry{}, err
		}
		for _, e := range others(KindWorker) {
			if e.Worker.Aadhaar == w.Aadhaar {
				return Entry{}, fmt.Errorf("that Aadhaar number is already on the register for %s (entry #%d): correct that entry instead", e.Worker.Name, e.Seq)
			}
		}
		entry.Worker, entry.On = &w, today

	case KindWithdraw:
		old, ok := find(r.Root(in.Target))
		if !ok || old.Seq != in.Target {
			return Entry{}, fmt.Errorf("entry #%d is not a counted entry here", in.Target)
		}
		if old.Kind == KindFacts {
			return Entry{}, errors.New("the facts of the work cannot be withdrawn, only corrected")
		}
		if in.Note == "" {
			return Entry{}, errors.New("say why the entry is withdrawn")
		}
		root := r.Root(old.Seq)
		for _, e := range effective {
			if (e.Kind == KindPayment && e.How == HowDeducted && old.Kind == KindBill && e.Target == root) ||
				(e.Kind == KindProof && old.Kind == KindPayment && e.Target == root) {
				return Entry{}, fmt.Errorf("entry #%d depends on it: withdraw that first", e.Seq)
			}
		}
		entry.Target, entry.On = in.Target, today

	default:
		return Entry{}, fmt.Errorf("%q is not something this register records", in.Kind)
	}

	r.Entries = append(r.Entries, entry)
	return entry, nil
}

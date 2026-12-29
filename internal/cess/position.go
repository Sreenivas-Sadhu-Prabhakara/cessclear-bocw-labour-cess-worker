package cess

import (
	"fmt"
	"sort"
)

// EstimateLine is one self-assessment (Form XVI) with the cess it works out to.
type EstimateLine struct {
	Seq          int    `json:"seq"`
	Year         int    `json:"year"`
	Label        string `json:"label"`
	On           Date   `json:"on"`
	Cost         int64  `json:"cost"`
	Land         int64  `json:"land"`
	Compensation int64  `json:"compensation"`
	Base         int64  `json:"base"`
	Cess         int64  `json:"cess"`
	CessBP       int    `json:"cessBP"`
	InterestBP   int    `json:"interestBP"`
	DueOn        Date   `json:"dueOn"`
	RatesBasis   string `json:"ratesBasis"`
	Engineer     string `json:"engineer"`
}

// BillLine is one running bill with the cess on it and what the client deducted.
type BillLine struct {
	Seq      int    `json:"seq"`
	Root     int    `json:"root"`
	Ref      string `json:"ref"`
	On       Date   `json:"on"`
	Gross    int64  `json:"gross"`
	Excluded int64  `json:"excluded"`
	Base     int64  `json:"base"`
	Cess     int64  `json:"cess"`
	CessBP   int    `json:"cessBP"`
	Deducted int64  `json:"deducted"`
	Short    int64  `json:"short"` // cess not deducted by the client; negative = more deducted
	Flags    []Flag `json:"flags"`
}

// PaymentLine is one payment or deduction.
type PaymentLine struct {
	Seq       int    `json:"seq"`
	Root      int    `json:"root"`
	On        Date   `json:"on"`
	Ref       string `json:"ref"`
	Amount    int64  `json:"amount"`
	How       string `json:"how"`
	Bill      string `json:"bill"`
	DepositBy Date   `json:"depositBy"`
	ProofOn   Date   `json:"proofOn"`
	ProofRef  string `json:"proofRef"`
}

// Portion is the part of one due settled by one payment.
type Portion struct {
	Seq      int   `json:"seq"`
	PaidOn   Date  `json:"paidOn"`
	Amount   int64 `json:"amount"`
	Months   int   `json:"months"`
	Interest int64 `json:"interest"`
}

// Due is an amount of cess that falls due on a day.
type Due struct {
	Label        string    `json:"label"`
	DueOn        Date      `json:"dueOn"` // zero: cannot be dated yet
	Amount       int64     `json:"amount"`
	Paid         int64     `json:"paid"`
	Outstanding  int64     `json:"outstanding"`
	InterestBP   int       `json:"interestBP"`
	Portions     []Portion `json:"portions"`
	OpenMonths   int       `json:"openMonths"`
	OpenInterest int64     `json:"openInterest"`
	Interest     int64     `json:"interest"`
	Status       string    `json:"status"` // paid, not_due, overdue, undated
}

// Position is everything worked out for one project on a day.
type Position struct {
	Project   Project         `json:"project"`
	AsOf      Date            `json:"asOf"`
	Facts     *Facts          `json:"facts"`
	Estimates []EstimateLine  `json:"estimates"`
	Bills     []BillLine      `json:"bills"`
	Payments  []PaymentLine   `json:"payments"`
	Order     *Entry          `json:"order"`
	Completed Date            `json:"completed"`
	Stopped   Date            `json:"stopped"`
	Filed     map[string]Date `json:"filed"`

	Assessed   int64  `json:"assessed"`   // cess on the self-assessments
	BilledBase int64  `json:"billedBase"` // work billed, less exclusions
	Billed     int64  `json:"billed"`     // cess on the bills
	Liability  int64  `json:"liability"`
	Basis      string `json:"basis"`

	Paid         int64 `json:"paid"`
	PaidDirect   int64 `json:"paidDirect"`
	PaidDeducted int64 `json:"paidDeducted"`
	NoProof      int64 `json:"noProof"`
	Balance      int64 `json:"balance"` // liability less paid; negative is paid in excess

	Dues            []Due `json:"dues"`
	Interest        int64 `json:"interest"`     // worked out on every due, paid portions and open ones
	InterestPaid    int64 `json:"interestPaid"` // recorded as interest payments
	InterestUndated bool  `json:"interestUndated"`
	Overpaid        int64 `json:"overpaid"`

	Notes []Flag   `json:"notes"`
	Scope []Flag   `json:"scope"`
	Draft []string `json:"draft"`
}

// MonthsLate counts months "or part thereof" from a due date to a payment
// date, as rule 42(2) does: paid on or before the due date is 0, one day late
// is 1, a month and a day late is 2.
func MonthsLate(due, paid Date) int {
	if due.Zero() || !paid.After(due) {
		return 0
	}
	n := 1
	for AddMonths(due, n).Before(paid) {
		n++
	}
	return n
}

// Interest is cess × months × rate, rounded half up to the paisa.
func Interest(amount int64, months, bp int) int64 {
	return PercentOf(amount, months*bp)
}

// Position works out one project's cess on a day.
func (r *Register) Position(id string, asOf Date) (Position, error) {
	project, ok := r.Project(id)
	if !ok {
		return Position{}, fmt.Errorf("there is no project %q", id)
	}
	fig := r.Figures
	p := Position{Project: project, AsOf: asOf, Estimates: []EstimateLine{}, Bills: []BillLine{}, Payments: []PaymentLine{},
		Filed: map[string]Date{}, Dues: []Due{}, Notes: []Flag{}, Scope: []Flag{}, Draft: []string{}}
	effective := r.Effective(id)
	bills := map[int]int{} // root -> index in p.Bills
	proofs := map[int]Entry{}
	for _, e := range effective {
		switch e.Kind {
		case KindFacts:
			f := *e.Facts
			p.Facts = &f
		case KindEstimate:
			base := e.Cost - e.Land - e.Compensation
			p.Estimates = append(p.Estimates, EstimateLine{Seq: e.Seq, Year: e.Year, Label: yearLabel(e.Year), On: e.On, Cost: e.Cost,
				Land: e.Land, Compensation: e.Compensation, Base: base, Cess: PercentOf(base, e.CessBP), CessBP: e.CessBP,
				InterestBP: e.InterestBP, DueOn: e.DueOn, RatesBasis: e.RatesBasis, Engineer: e.Engineer})
		case KindBill:
			base := e.Amount - e.Excluded
			bills[r.Root(e.Seq)] = len(p.Bills)
			p.Bills = append(p.Bills, BillLine{Seq: e.Seq, Root: r.Root(e.Seq), Ref: e.Ref, On: e.On, Gross: e.Amount, Excluded: e.Excluded,
				Base: base, Cess: PercentOf(base, e.CessBP), CessBP: e.CessBP, Flags: []Flag{}})
		case KindProof:
			proofs[e.Target] = e
		case KindOrder:
			o := e
			p.Order = &o
		case KindCompletion:
			p.Completed = e.On
		case KindStoppage:
			p.Stopped = e.On
		case KindFiled:
			if d, seen := p.Filed[e.Form]; !seen || e.On.After(d) {
				p.Filed[e.Form] = e.On
			}
		}
	}
	for _, e := range effective {
		if e.Kind != KindPayment {
			continue
		}
		line := PaymentLine{Seq: e.Seq, Root: r.Root(e.Seq), On: e.On, Ref: e.Ref, Amount: e.Amount, How: e.How}
		if e.How == HowInterest {
			p.InterestPaid += e.Amount
			p.Payments = append(p.Payments, line)
			continue
		}
		p.Paid += e.Amount
		if e.How == HowDeducted {
			p.PaidDeducted += e.Amount
			if i, ok := bills[e.Target]; ok {
				p.Bills[i].Deducted += e.Amount
				line.Bill = p.Bills[i].Ref
			}
			line.DepositBy = AddDays(e.On, fig.DepositDays)
			if pr, ok := proofs[line.Root]; ok {
				line.ProofOn, line.ProofRef = pr.On, pr.Ref
			} else {
				p.NoProof += e.Amount
			}
		} else {
			p.PaidDirect += e.Amount
		}
		p.Payments = append(p.Payments, line)
	}
	sort.SliceStable(p.Estimates, func(i, j int) bool { return p.Estimates[i].Year < p.Estimates[j].Year })
	sort.SliceStable(p.Bills, func(i, j int) bool { return p.Bills[i].On.Before(p.Bills[j].On) })
	sort.SliceStable(p.Payments, func(i, j int) bool {
		if p.Payments[i].On != p.Payments[j].On {
			return p.Payments[i].On.Before(p.Payments[j].On)
		}
		return p.Payments[i].Seq < p.Payments[j].Seq
	})

	for _, e := range p.Estimates {
		p.Assessed += e.Cess
	}
	deductedRoute := p.Facts != nil && p.Facts.Route == RouteDeducted
	for i := range p.Bills {
		b := &p.Bills[i]
		p.BilledBase += b.Base
		p.Billed += b.Cess
		b.Short = b.Cess - b.Deducted
		if deductedRoute || b.Deducted > 0 {
			switch {
			case b.Deducted == 0:
				b.Flags = append(b.Flags, Flag{"bad", fmt.Sprintf("No deduction recorded: %s of cess on this bill is unpaid until the client deducts it or you pay it.", FormatAmount(b.Cess))})
			case b.Short > 100:
				b.Flags = append(b.Flags, Flag{"bad", fmt.Sprintf("The client deducted %s less than %s of the work value. You still owe that %s (rule 43 counts cess deducted at source).", FormatAmount(b.Short), FormatPercent(b.CessBP), FormatAmount(b.Short))})
			case b.Short > 0:
				b.Flags = append(b.Flags, Flag{"info", fmt.Sprintf("%s less deducted than %s of the work value: a difference of up to ₹1 is probably the client rounding to the rupee, but it still counts.", FormatAmount(b.Short), FormatPercent(b.CessBP))})
			case b.Short < 0:
				b.Flags = append(b.Flags, Flag{"warn", fmt.Sprintf("The client deducted %s more than %s of the work value. Check the bill.", FormatAmount(-b.Short), FormatPercent(b.CessBP))})
			default:
				b.Flags = append(b.Flags, Flag{"ok", "The deduction matches the cess on this bill."})
			}
		}
	}

	// What is owed.
	switch {
	case p.Order != nil:
		p.Liability = p.Order.Amount
		p.Basis = fmt.Sprintf("the assessment order %s", p.Order.Ref)
	case p.Billed > p.Assessed:
		p.Liability = p.Billed
		p.Basis = "the cess on your recorded bills, which is more than your self-assessment"
	default:
		p.Liability = p.Assessed
		p.Basis = "your self-assessment"
		if p.Assessed == 0 {
			p.Basis = "nothing recorded yet"
		}
	}
	p.Balance = p.Liability - p.Paid

	// When it falls due: each self-assessment on its own date, then anything
	// above them on the order's date, or within the final period after completion.
	for _, e := range p.Estimates {
		p.Dues = append(p.Dues, Due{Label: fmt.Sprintf("Advance cess, %s self-assessment (#%d)", e.Label, e.Seq), DueOn: e.DueOn, Amount: e.Cess, InterestBP: e.InterestBP})
	}
	if extra := p.Liability - p.Assessed; extra > 0 {
		d := Due{Amount: extra, InterestBP: fig.InterestBP}
		switch {
		case p.Order != nil:
			d.Label, d.DueOn, d.InterestBP = fmt.Sprintf("Balance under assessment order %s", p.Order.Ref), p.Order.DueOn, p.Order.InterestBP
		case !p.Completed.Zero():
			d.Label, d.DueOn = fmt.Sprintf("Cess above the self-assessment, due within %d days of completion (s. 103(1))", fig.FinalPayDays), AddDays(p.Completed, fig.FinalPayDays)
		case p.Assessed == 0:
			d.Label = "Cess on billed work: not dated until the work is completed or an assessment order fixes a date"
		default:
			d.Label = "Cess on billed work above your self-assessment: not dated until you revise the self-assessment or the work is completed"
		}
		p.Dues = append(p.Dues, d)
	}
	// An order below the self-assessment lowers what is owed: trim the latest dues.
	total := int64(0)
	for _, d := range p.Dues {
		total += d.Amount
	}
	for i := len(p.Dues) - 1; i >= 0 && total > p.Liability; i-- {
		cut := min(p.Dues[i].Amount, total-p.Liability)
		p.Dues[i].Amount -= cut
		total -= cut
	}
	sort.SliceStable(p.Dues, func(i, j int) bool {
		a, b := p.Dues[i].DueOn, p.Dues[j].DueOn
		if a.Zero() != b.Zero() {
			return !a.Zero()
		}
		return a.Before(b)
	})
	for i := range p.Dues {
		p.Dues[i].Outstanding = p.Dues[i].Amount
		p.Dues[i].Portions = []Portion{}
	}
	// Payments settle the earliest due first, in date order, whatever order they were typed in.
	for _, pay := range p.Payments {
		if pay.How == HowInterest {
			continue
		}
		left := pay.Amount
		for i := range p.Dues {
			d := &p.Dues[i]
			if left == 0 {
				break
			}
			if d.Outstanding == 0 {
				continue
			}
			take := min(left, d.Outstanding)
			months := MonthsLate(d.DueOn, pay.On)
			d.Portions = append(d.Portions, Portion{Seq: pay.Seq, PaidOn: pay.On, Amount: take, Months: months, Interest: Interest(take, months, d.InterestBP)})
			d.Outstanding -= take
			d.Paid += take
			left -= take
		}
		p.Overpaid += left
	}
	for i := range p.Dues {
		d := &p.Dues[i]
		for _, pt := range d.Portions {
			d.Interest += pt.Interest
		}
		switch {
		case d.Outstanding == 0:
			d.Status = "paid"
		case d.DueOn.Zero():
			d.Status = "undated"
			p.InterestUndated = true
		case asOf.After(d.DueOn):
			d.Status = "overdue"
			d.OpenMonths = MonthsLate(d.DueOn, asOf)
			d.OpenInterest = Interest(d.Outstanding, d.OpenMonths, d.InterestBP)
			d.Interest += d.OpenInterest
		default:
			d.Status = "not_due"
		}
		p.Interest += d.Interest
	}

	r.notes(&p)
	return p, nil
}

func (r *Register) notes(p *Position) {
	fig := r.Figures
	add := func(level, format string, a ...any) {
		p.Notes = append(p.Notes, Flag{level, fmt.Sprintf(format, a...)})
	}
	if p.Facts == nil {
		add("bad", "Record the facts of the work first: when it commenced and how the cess is collected. Without them no date here can be worked out.")
	} else {
		if p.Facts.Commenced.Zero() {
			add("warn", "No commencement date: the %s date cannot be worked out.", fig.FormXV)
		} else if p.Facts.Commenced.Before(LabourCodesFrom) {
			add("info", "This work began on %s, before the Labour Codes came into force on %s. Cess for the time before that fell under the Building and Other Construction Workers' Welfare Cess Act 1996 and its 1998 Rules (now repealed; interest under that Act was 2%% a month). This tool works everything at today's figures and the 2026 form numbers: check older periods with your assessing officer.", p.Facts.Commenced, LabourCodesFrom)
		}
		if p.Facts.Route == RouteAdvance && len(p.Estimates) == 0 {
			add("bad", "No self-assessment recorded. Rule 41(2)(a) asks for the cess in advance, on a self-assessment certified by a chartered engineer, at approval or before the work begins.")
		}
		if p.Facts.DurationMonths > 12 && len(p.Estimates) == 1 && p.Estimates[0].Year == 0 {
			add("info", "The work is expected to last over a year. The proviso to rule 41(2)(c) lets the advance cover the cost of the first year only, with later years paid as they come: record year-by-year self-assessments if that is what you do.")
		}
	}
	for _, e := range p.Estimates {
		if e.Engineer == "" {
			add("warn", "The %s self-assessment (#%d) names no chartered engineer: rule 41(2)(a) asks for it to be certified by one.", e.Label, e.Seq)
		}
	}
	if p.Order == nil && p.Assessed > 0 && p.Billed > p.Assessed {
		add("warn", "Work billed so far carries %s of cess, %s more than your self-assessment of %s. The amount owed is shown on the billed figure. Revise the self-assessment, and %s if the plan changed.",
			FormatAmount(p.Billed), FormatAmount(p.Billed-p.Assessed), FormatAmount(p.Assessed), fig.FormXV)
	}
	if p.NoProof > 0 {
		add("warn", "%s was deducted by the client with no proof yet that it reached the Board. Rule 42(1) treats the deduction date as your payment date, but rule 41(2)(d) gives the client %d days to deposit it: ask for the receipt.", FormatAmount(p.NoProof), fig.DepositDays)
	}
	if p.Overpaid > 0 {
		add("info", "%s has been paid beyond what is worked out here. If the work was reduced or stopped, %s claims a refund; otherwise the final assessment adjusts it (rule 41(2)(g)).", FormatAmount(p.Overpaid), fig.FormXVII)
	}
	if p.InterestUndated {
		add("warn", "Some cess has no due date yet, so the interest on it is not worked out. That is not the same as no interest.")
	}
	if p.Assessed > 0 {
		if p.Assessed > fig.ScrutinyAbove {
			add("info", "The self-assessed cess is above %s, so the assessing officer scrutinises the %s return (rule 41(4)(a)). If no order comes within 180 days of the return, the self-assessment is deemed final.", FormatAmount(fig.ScrutinyAbove), fig.FormXVIII)
		} else {
			add("info", "The self-assessed cess is not above %s, so under rule 41(4)(a) the officer does not scrutinise the return.", FormatAmount(fig.ScrutinyAbove))
		}
	}
	// s. 2(6): what is not "building or other construction work". Shown with
	// the rule and never as an exemption the tool has granted.
	if f := p.Facts; f != nil {
		scope := func(level, format string, a ...any) {
			p.Scope = append(p.Scope, Flag{level, fmt.Sprintf(format, a...)})
		}
		if f.MaxWorkers == 0 {
			scope("info", "Workers not entered, so the ten-worker line in s. 2(6) is not checked.")
		} else if f.MaxWorkers < fig.MinWorkers {
			scope("warn", "You entered %d workers. Section 2(6) of the Code leaves out work \"employing less than ten workers in the preceding twelve months\". How the ten are counted is not spelt out there: confirm with the assessing officer before you treat this work as outside the cess.", f.MaxWorkers)
		} else {
			scope("info", "You entered %d workers, not below the line of %d in s. 2(6): the small-work exclusion does not apply on that figure.", f.MaxWorkers, fig.MinWorkers)
		}
		if f.OwnResidence {
			cost := int64(0)
			for _, e := range p.Estimates {
				cost += e.Cost - e.Land
			}
			switch {
			case cost == 0:
				scope("warn", "Marked as the own residence of an individual or group of individuals, but no estimated cost is recorded, so the %s line in s. 2(6) cannot be checked.", FormatAmount(fig.OwnHomeLimit))
			case cost <= fig.OwnHomeLimit:
				scope("warn", "Marked as the own residence of an individual or group of individuals, with an estimated cost (land left out) of %s, not over %s. Section 2(6) leaves such work out of \"building or other construction work\". Confirm with the assessing officer; the State may have notified a different amount.", FormatAmount(cost), FormatAmount(fig.OwnHomeLimit))
			default:
				scope("info", "Marked as the own residence of an individual or group of individuals, but the estimated cost (land left out) of %s is over %s: the own-residence exclusion in s. 2(6) does not reach it.", FormatAmount(cost), FormatAmount(fig.OwnHomeLimit))
			}
		}
		if f.FactoryOrMine {
			scope("warn", "Marked as related to a factory or mine. Section 2(6) leaves such work out of \"building or other construction work\". Confirm with the assessing officer.")
		}
	}
	if !fig.Confirmed {
		p.Draft = append(p.Draft, "The figures have not been confirmed for your State.")
	}
	for _, s := range r.Stale() {
		if s.ProjectID == p.Project.ID {
			p.Draft = append(p.Draft, fmt.Sprintf("Entry #%d (%s %s) was %s. Correct it to recount.", s.Seq, s.Kind, s.Ref, s.Why))
		}
	}
}

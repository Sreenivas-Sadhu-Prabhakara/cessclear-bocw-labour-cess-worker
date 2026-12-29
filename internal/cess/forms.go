package cess

import (
	"errors"
	"fmt"
	"strings"
)

// This file is the only place a worksheet's layout lives.
//
// Forms XV, XVI, XVII and XVIII follow the item lists printed in the Social
// Security (Central) Rules, 2026, as published in the Gazette of India (PRS
// copy, see SrcRules). They are working sheets to copy from, not the forms: a
// State with its own final rules may use another layout or number, and
// signing, sealing and the chartered engineer's certificate are the
// employer's. The payment worksheet and the worker registration sheet are
// this tool's own layout: the central rules prescribe neither, and every
// State Board has its own application.

// Row is one numbered item of a worksheet.
type Row struct {
	No    string `json:"no"`
	Label string `json:"label"`
	Value string `json:"value"`
	Blank bool   `json:"blank,omitempty"` // left for the employer to fill in by hand
}

// Worksheet is one printable sheet.
type Worksheet struct {
	Form        string   `json:"form"`
	Title       string   `json:"title"`
	Layout      string   `json:"layout"`
	Rows        []Row    `json:"rows"`
	Declaration []string `json:"declaration"`
	Signed      []string `json:"signed"`
	Draft       []string `json:"draft"`
	Warnings    []string `json:"warnings"`
}

var declaration = []string{
	"I/We hereby declare that the particulars given above are true to the best of my/our knowledge and belief and I/We hereby declare that nothing has been concealed or any fact has been mis-represented in the above calculation made by me/us.",
	"I/We hereby declare that I/We am/are quite aware of the penal provisions of the Code on Social Security, 2020 (36 of 2020) and if in future anything mentioned in the above self-assessment of cess amount, is found to be incorrect or inappropriate or any incidence of hiding the facts or under calculation of cess amount is found, punitive action may be taken against me/us.",
}

var signed = []string{"Signature and seal of employer", "Name:", "Date:", "Place:", "Mobile Number:", "E-mail (if any):"}

// WorksheetForms are the sheets a project offers.
var WorksheetForms = []string{"XV", "XVI", "XVII", "XVIII", "payment"}

func fill(v string) string {
	if strings.TrimSpace(v) == "" {
		return "(fill in)"
	}
	return v
}

func dateOr(d Date, missing string) string {
	if d.Zero() {
		return missing
	}
	return d.String()
}

// ProjectWorksheet builds one sheet for a project.
func (r *Register) ProjectWorksheet(id, form string, asOf Date) (Worksheet, error) {
	pos, err := r.Position(id, asOf)
	if err != nil {
		return Worksheet{}, err
	}
	fig, em := r.Figures, r.Employer
	facts := Facts{}
	if pos.Facts != nil {
		facts = *pos.Facts
	}
	label := fig.Label(form)
	layout := fmt.Sprintf("Working sheet laid out on Form %s as printed in the Social Security (Central) Rules, 2026. Your figures call this form %q for %s. A State with its own rules may use another form: copy these figures onto the prescribed one. This tool files nothing.", form, label, fill(fig.State))
	w := Worksheet{Form: form, Layout: layout, Declaration: declaration, Signed: signed, Draft: append([]string{}, pos.Draft...), Warnings: []string{}}

	head := []Row{
		{"1", "Name and address (permanent) of the establishment", fill(joinNonEmpty(em.Establishment, em.Address)), em.Establishment == ""},
		{"2", "Name of the employer and address details", fill(joinNonEmpty(em.Name, em.Address)), em.Name == ""},
		{"3", "Name and address or location of place where the building or other construction work is carried on", fill(joinNonEmpty(pos.Project.Name, pos.Project.Site)), false},
		{"4", "Name, designation and address of the authorised person along with contact details", fill(joinNonEmpty(em.Authorised, em.Mobile, em.Email)), em.Authorised == ""},
		{"5", "Correspondence address for the building or other construction work", fill(em.Address), em.Address == ""},
		{"6", "Nature of construction work", fill(facts.Nature), facts.Nature == ""},
		{"7", "Date of commencement of work (in case construction has started)", dateOr(facts.Commenced, "(fill in)"), facts.Commenced.Zero()},
		{"8", "Approximate duration of work", months(facts.DurationMonths), facts.DurationMonths == 0},
	}
	estCost, rates, engineer := int64(0), []string{}, []string{}
	for _, e := range pos.Estimates {
		estCost += e.Cost
		if e.RatesBasis != "" {
			rates = append(rates, e.RatesBasis)
		}
		if e.Engineer != "" {
			engineer = append(engineer, e.Engineer)
		}
	}
	advance, yearly := r.paidSplit(pos)
	paidRows := func(advNo, yearNo, totalNo string) []Row {
		rows := []Row{{advNo, "Advance cess paid, along with details (at the time of approval of the project or before the commencement of the construction work) or deduction at source", FormatAmount(advance) + paidDetail(pos, facts.Commenced), false}}
		if len(yearly) == 0 {
			rows = append(rows, Row{yearNo, "Details of cess paid (when duration of the work is more than one year)", "none recorded", false})
		}
		for i, amt := range yearly {
			rows = append(rows, Row{fmt.Sprintf("%s.%d", yearNo, i+1), fmt.Sprintf("Cess paid in year %d from commencement", i+1), FormatAmount(amt), false})
		}
		return append(rows, Row{totalNo, fmt.Sprintf("Total amount of the cess paid (%s + %s)", advNo, yearNo), FormatAmount(pos.PaidDirect + pos.PaidDeducted), false})
	}
	rateText := FormatPercent(fig.CessBP)
	if len(pos.Bills) > 0 {
		rateText = FormatPercent(pos.Bills[0].CessBP)
	}
	incurredRows := func(costNo, cessNo string) []Row {
		if len(pos.Bills) == 0 {
			w.Warnings = append(w.Warnings, "No bills are recorded, so the incurred cost and the cess on it are left blank.")
			return []Row{{costNo, "Total incurred cost of the construction work", "(fill in)", true}, {cessNo, "Total amount of cess payable", "(fill in)", true}}
		}
		w.Warnings = append(w.Warnings, "The incurred cost is the work value of your recorded bills less the land and compensation you left out of them. If your certified incurred cost differs, use that figure and work the cess again.")
		return []Row{
			{costNo, "Total incurred cost of the construction work", fmt.Sprintf("%s (from %d recorded bills, %s of land or compensation left out)", FormatAmount(pos.BilledBase), len(pos.Bills), FormatAmount(sumExcluded(pos))), false},
			{cessNo, "Total amount of cess payable: percentage of total incurred cost as notified × total incurred cost", fmt.Sprintf("%s × %s = %s (each bill rounded half up to the paisa)", rateText, FormatAmount(pos.BilledBase), FormatAmount(pos.Billed)), false},
		}
	}
	settle := func(outNo, proofNo, overNo, bankNo, remNo string) []Row {
		paid := pos.PaidDirect + pos.PaidDeducted
		return []Row{
			{outNo, "Amount of outstanding cess", FormatAmount(max(0, pos.Billed-paid)), false},
			{proofNo, "Proof of payment of outstanding cess, if applicable", "(attach)", true},
			{overNo, "Amount of overpaid cess, if applicable", FormatAmount(max(0, paid-pos.Billed)), false},
			{bankNo, "In case overpaid, details of the bank account in which excess amount is to be refunded", "(fill in)", true},
			{remNo, "Remarks, if any", "", true},
		}
	}

	switch form {
	case "XV":
		w.Title = "Information for commencement or modification in respect of building or other construction work by the employer"
		w.Rows = append(head, Row{"9", "Details of any change or modifications in the construction work", "(fill in, if this is a modification)", true})
		w.Declaration = []string{"I/we hereby intimate that the building or other construction work (name of work) having registration number ………… dated ………… is likely to commence or is likely to modify with effect from (date) / [on (date)]."}
	case "XVI":
		w.Title = "Format for self-assessment of cess for building or other construction work to be furnished by employer"
		if len(pos.Estimates) == 0 {
			return Worksheet{}, errors.New("record a self-assessment first: this sheet is built from it")
		}
		w.Rows = append(head,
			Row{"9", "Total proposed area of construction work", fill(facts.Area), facts.Area == ""},
			Row{"10", "Total estimated cost of the construction based on the rates of (PWD or CPWD or RERA or some other rates, as the case may be) along with documents (original) as per rule 41", fmt.Sprintf("%s, on %s", FormatAmount(estCost), fill(strings.Join(rates, "; "))), false},
			Row{"11", "Total estimated cost of construction as certified by chartered engineer", fmt.Sprintf("%s, certified by %s", FormatAmount(estCost), fill(strings.Join(engineer, "; "))), len(engineer) == 0},
			Row{"12", "Amount of provisional cess: percentage of total estimated cost as notified × total estimated cost", estimateWorking(pos), false},
		)
		w.Rows = append(w.Rows, paidRows("13", "14", "15")...)
	case "XVII":
		w.Title = "Notice for stoppage or reduction of building or other construction work"
		if pos.Stopped.Zero() {
			return Worksheet{}, errors.New("record the stoppage or reduction first")
		}
		w.Rows = []Row{
			{"1", "Name of establishment", fill(em.Establishment), em.Establishment == ""},
			{"2", "Registration number of establishment", "(fill in)", true},
			{"3", "Address of establishment", fill(em.Address), em.Address == ""},
			{"4", "Date of commencement of work", dateOr(facts.Commenced, "(fill in)"), facts.Commenced.Zero()},
			{"5", "Approximate proposed period of work", months(facts.DurationMonths), facts.DurationMonths == 0},
			{"6", "Date of stoppage or reduction of the building or other construction work", pos.Stopped.String(), false},
			{"7", "Total estimated cost of the construction based on the rates of (PWD or CPWD or RERA or some other rates)", FormatAmount(estCost), false},
		}
		w.Rows = append(w.Rows, incurredRows("8", "9")...)
		w.Rows = append(w.Rows, paidRows("10", "11", "12")...)
		w.Rows = append(w.Rows, settle("13", "14", "15", "16", "17")...)
	case "XVIII":
		w.Title = "Return on completion of building or other construction work submitted by employer"
		if pos.Completed.Zero() {
			return Worksheet{}, errors.New("record the completion date first")
		}
		dur := "(fill in)"
		if !facts.Commenced.Zero() {
			dur = fmt.Sprintf("%d days (%s to %s)", DaysBetween(facts.Commenced, pos.Completed)+1, facts.Commenced, pos.Completed)
		}
		w.Rows = append(head[:7],
			Row{"8", "Date of completion of work", pos.Completed.String(), false},
			Row{"9", "Duration of work", dur, facts.Commenced.Zero()},
			Row{"10", "Total completed area of construction work", fill(facts.Area), facts.Area == ""},
			Row{"11", "Total estimated cost of the construction based on the rates of (PWD or CPWD or RERA or some other rates)", FormatAmount(estCost), false},
		)
		w.Rows = append(w.Rows, incurredRows("12", "13")...)
		w.Rows = append(w.Rows, paidRows("14", "15", "16")...)
		w.Rows = append(w.Rows, settle("17", "18", "19", "20", "21")...)
	case "payment":
		w.Title = "Cess payment worksheet (challan preparation)"
		w.Layout = "This tool's own working layout, not a prescribed challan. Pay through the route your State Board or local authority uses; the amounts below are worked out from your entries only."
		w.Declaration = nil
		w.Signed = []string{"Prepared by:", "Date:"}
		w.Rows = []Row{
			{"1", "Establishment", fill(em.Establishment), em.Establishment == ""},
			{"2", "Work", fill(joinNonEmpty(pos.Project.Name, pos.Project.Site)), false},
			{"3", "Payable to", fmt.Sprintf("State Building Workers' Welfare Board, %s", fill(fig.State)), false},
			{"4", "Cess owed, on " + pos.Basis, FormatAmount(pos.Liability), false},
			{"5", "Cess paid or deducted at source so far", FormatAmount(pos.PaidDirect + pos.PaidDeducted), false},
		}
		n := 6
		outstanding := int64(0)
		for _, d := range pos.Dues {
			if d.Outstanding == 0 {
				continue
			}
			outstanding += d.Outstanding
			when := "not dated yet"
			if !d.DueOn.Zero() {
				when = "due " + d.DueOn.String()
			}
			w.Rows = append(w.Rows, Row{fmt.Sprint(n), d.Label, fmt.Sprintf("%s, %s", FormatAmount(d.Outstanding), when), false})
			n++
		}
		w.Rows = append(w.Rows,
			Row{fmt.Sprint(n), "Cess outstanding", FormatAmount(outstanding), false},
			Row{fmt.Sprint(n + 1), fmt.Sprintf("Interest worked out to %s at the rate in each entry, per month or part of a month (rule 42(2)), less interest already paid", asOf), FormatAmount(pos.Interest - pos.InterestPaid), false},
			Row{fmt.Sprint(n + 2), "Total to clear everything worked out here (cess outstanding, dated or not, plus interest)", FormatAmount(outstanding + max(0, pos.Interest-pos.InterestPaid)), false},
			Row{fmt.Sprint(n + 3), "Challan or transaction reference, once paid", "(fill in)", true},
		)
		if pos.InterestUndated {
			w.Warnings = append(w.Warnings, "Some cess has no due date, so no interest is worked out on it. That is not the same as no interest.")
		}
		w.Warnings = append(w.Warnings, "Interest here runs from the due dates you recorded. Rule 42(2) runs it from the date in the assessment order; the officer's figure decides.")
	default:
		return Worksheet{}, fmt.Errorf("%q is not a worksheet this tool makes", form)
	}
	if form != "payment" {
		w.Title = label + " — " + w.Title
	}
	return w, nil
}

// WorkerWorksheet is the registration sheet for one worker. It is the only
// place the full Aadhaar number is shown.
func (r *Register) WorkerWorksheet(root int, asOf Date) (Worksheet, error) {
	e, ok := r.WorkerByRoot(root)
	if !ok {
		return Worksheet{}, fmt.Errorf("there is no worker #%d on the register", root)
	}
	wk, em := *e.Worker, r.Employer
	checks, meets := Registration(wk, asOf)
	w := Worksheet{Form: "registration", Title: "Registration of a building worker as a beneficiary — working sheet",
		Layout:      "This tool's own working layout. Section 106 of the Code says who is to be registered; each State Board has its own application form and list of documents. Copy these details onto your Board's form.",
		Declaration: []string{fmt.Sprintf("Certified that %s has been engaged in building or other construction work under me for %d days during the twelve months before %s.", wk.Name, wk.DaysWorked, wk.DaysAsOn)},
		Signed:      []string{"Signature and seal of employer", "Name: " + em.Name, "Date:", "Place:"},
		Draft:       []string{}, Warnings: []string{}}
	w.Rows = []Row{
		{"1", "Name of the worker", wk.Name, false},
		{"2", "Trade", wk.Trade, false},
		{"3", "Aadhaar number", FullAadhaar(wk.Aadhaar), false},
		{"4", "Date of birth", wk.Born.String(), false},
		{"5", "Age on " + asOf.String(), fmt.Sprintf("%d years", Age(wk.Born, asOf)), false},
		{"6", "Address", fill(wk.Address), wk.Address == ""},
		{"7", "Daily wage", FormatAmount(wk.DailyWage) + " a day", false},
		{"8", "Employer", fill(joinNonEmpty(em.Establishment, em.Address)), em.Establishment == ""},
		{"9", "Days of building or other construction work in the preceding twelve months", fmt.Sprintf("%d days, worked out on %s", wk.DaysWorked, wk.DaysAsOn), false},
	}
	for i, c := range checks {
		mark := "met"
		if !c.OK {
			mark = "NOT met"
		}
		w.Rows = append(w.Rows, Row{fmt.Sprintf("10.%d", i+1), "Section 106: " + c.Rule, fmt.Sprintf("%s: %s", mark, c.Found), false})
	}
	if !meets {
		w.Warnings = append(w.Warnings, "On the figures typed, a condition of section 106 is not met. The Board will not register the worker on these figures.")
	}
	if wk.BoardReg != "" {
		w.Warnings = append(w.Warnings, fmt.Sprintf("Already recorded as registered: %s on %s.", wk.BoardReg, wk.BoardRegOn))
	}
	w.Warnings = append(w.Warnings, "This sheet shows the full Aadhaar number. Print it only to hand to the Board, and do not leave copies on a shared computer.")
	return w, nil
}

// paidSplit separates direct payments into the advance (on or before
// commencement, plus every deduction at source) and each year from
// commencement after that.
func (r *Register) paidSplit(pos Position) (int64, []int64) {
	start := Date{}
	if pos.Facts != nil {
		start = pos.Facts.Commenced
	}
	advance, yearly := pos.PaidDeducted, []int64{}
	for _, pay := range pos.Payments {
		if pay.How != HowPaid {
			continue
		}
		if start.Zero() || !pay.On.After(start) {
			advance += pay.Amount
			continue
		}
		y := 0
		for !pay.On.Before(AddMonths(start, 12*(y+1))) {
			y++
		}
		for len(yearly) <= y {
			yearly = append(yearly, 0)
		}
		yearly[y] += pay.Amount
	}
	return advance, yearly
}

func paidDetail(pos Position, start Date) string {
	if start.Zero() {
		return " (no commencement date, so every payment is shown here)"
	}
	if pos.PaidDeducted > 0 {
		return fmt.Sprintf(" (includes %s deducted at source)", FormatAmount(pos.PaidDeducted))
	}
	return ""
}

func estimateWorking(pos Position) string {
	var parts []string
	total := int64(0)
	for _, e := range pos.Estimates {
		parts = append(parts, fmt.Sprintf("%s: %s × (%s − land %s − compensation %s = %s) = %s", e.Label, FormatPercent(e.CessBP),
			FormatAmount(e.Cost), FormatAmount(e.Land), FormatAmount(e.Compensation), FormatAmount(e.Base), FormatAmount(e.Cess)))
		total += e.Cess
	}
	return strings.Join(parts, "; ") + fmt.Sprintf(". Total estimated cess %s", FormatAmount(total))
}

func sumExcluded(pos Position) int64 {
	t := int64(0)
	for _, b := range pos.Bills {
		t += b.Excluded
	}
	return t
}

func months(n int) string {
	if n == 0 {
		return "(fill in)"
	}
	if n == 1 {
		return "1 month"
	}
	return fmt.Sprintf("%d months", n)
}

func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, ", ")
}

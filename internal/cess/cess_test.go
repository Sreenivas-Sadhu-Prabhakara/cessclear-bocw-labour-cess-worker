package cess

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var today = MustParseDate("2026-12-29")
var clock = time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

func confirmed() *Register {
	r := New()
	r.Figures.State, r.Figures.Confirmed, r.Figures.ConfirmedBy, r.Figures.ConfirmedOn = "Karnataka", true, "Tester", today
	return r
}

func must(t *testing.T, r *Register, e Entry) Entry {
	t.Helper()
	got, err := r.Append(e, today, clock)
	if err != nil {
		t.Fatalf("append %s: %v", e.Kind, err)
	}
	return got
}

func project(t *testing.T, r *Register, route string, commenced string) string {
	t.Helper()
	p, err := r.AddProject(Project{Name: "Block A"})
	if err != nil {
		t.Fatal(err)
	}
	must(t, r, Entry{Kind: KindFacts, Project: p.ID, Facts: &Facts{Commenced: MustParseDate(commenced), Route: route, DurationMonths: 10, MaxWorkers: 40}})
	return p.ID
}

func rupees(n int64) int64 { return n * 100 }

// Failure mode 1: the cess is worked on a figure that still holds land or
// employee compensation, or a typed comma changes the amount.
func TestCessBaseLeavesOutLandAndCompensation(t *testing.T) {
	r := confirmed()
	id := project(t, r, RouteAdvance, "2026-06-01")
	must(t, r, Entry{Kind: KindEstimate, Project: id, Cost: rupees(2_00_00_000), Land: rupees(40_00_000), Compensation: rupees(50_000), DueOn: MustParseDate("2026-06-01"), Engineer: "R. Iyer"})
	pos, _ := r.Position(id, today)
	// (2,00,00,000 − 40,00,000 − 50,000) × 1% = 1,59,50,000 × 1% = 1,59,500
	if pos.Estimates[0].Base != rupees(1_59_50_000) || pos.Assessed != rupees(1_59_500) {
		t.Fatalf("base %d cess %d", pos.Estimates[0].Base, pos.Assessed)
	}
	if _, err := r.Append(Entry{Kind: KindEstimate, Project: id, Year: 0, Cost: 100, Land: 80, Compensation: 30, DueOn: today}, today, clock); err == nil {
		t.Fatal("exclusions above the cost were accepted")
	}
	if _, err := r.Append(Entry{Kind: KindBill, Project: id, Ref: "RA-1", On: today, Amount: 100, Excluded: 101}, today, clock); err == nil {
		t.Fatal("bill exclusions above the work value were accepted")
	}
}

func TestParseAmountCommas(t *testing.T) {
	good := map[string]int64{"1,00,000": 1_00_000_00, "100,000": 1_00_000_00, "₹ 4,50,000.50": 4_50_000_50, "12,345": 12_345_00, "1.5": 150, "Rs. 80": 8000}
	for in, want := range good {
		got, err := ParseAmount(in)
		if err != nil || got != want {
			t.Errorf("%q: got %d %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1,5", "80,50", "1,00,00", "1,0000", "12,3456", "1.555", "-5", ""} {
		if _, err := ParseAmount(in); err == nil {
			t.Errorf("%q was accepted", in)
		} else if in != "" && !strings.Contains(err.Error(), in) {
			t.Errorf("%q: the message does not repeat what was typed: %v", in, err)
		}
	}
	// Round trip: what the page puts back into an input reads the same.
	for _, v := range []int64{0, 5, 1_59_500_00, 99_99_99_999_99} {
		plain := FormatAmount(v)
		got, err := ParseAmount(plain)
		if err != nil || got != v {
			t.Errorf("round trip %d → %q → %d %v", v, plain, got, err)
		}
	}
}

// Failure mode 2: the self-assessment stays at an old estimate while billed
// work runs past it, or a corrected bill is counted twice.
func TestLiabilityFollowsBilledWorkAboveTheEstimate(t *testing.T) {
	r := confirmed()
	id := project(t, r, RouteAdvance, "2026-06-01")
	must(t, r, Entry{Kind: KindEstimate, Project: id, Cost: rupees(50_00_000), DueOn: MustParseDate("2026-06-01"), Engineer: "R. Iyer"})
	must(t, r, Entry{Kind: KindPayment, Project: id, How: HowPaid, On: MustParseDate("2026-05-30"), Amount: rupees(50_000), Ref: "CH-1"})
	b1 := must(t, r, Entry{Kind: KindBill, Project: id, Ref: "RA-1", On: MustParseDate("2026-08-01"), Amount: rupees(30_00_000)})
	must(t, r, Entry{Kind: KindBill, Project: id, Ref: "RA-2", On: MustParseDate("2026-10-01"), Amount: rupees(25_00_000)})
	pos, _ := r.Position(id, today)
	if pos.Liability != rupees(55_000) || pos.Balance != rupees(5_000) {
		t.Fatalf("liability %d balance %d, want 55,000 and 5,000", pos.Liability, pos.Balance)
	}
	if !hasNote(pos.Notes, "more than your self-assessment") {
		t.Fatalf("the gap is not named: %+v", pos.Notes)
	}
	// The extra is not dated before completion, so its interest is not worked out, and it says so.
	if !pos.InterestUndated || !hasNote(pos.Notes, "not the same as no interest") {
		t.Fatal("undated cess read as interest-free")
	}
	// Correcting RA-1 replaces it; it is not counted twice.
	must(t, r, Entry{Kind: KindBill, Project: id, Supersedes: b1.Seq, Ref: "RA-1", On: MustParseDate("2026-08-01"), Amount: rupees(20_00_000)})
	pos, _ = r.Position(id, today)
	if len(pos.Bills) != 2 || pos.Billed != rupees(45_000) || pos.Liability != rupees(50_000) {
		t.Fatalf("after correction: %d bills, billed %d, liability %d", len(pos.Bills), pos.Billed, pos.Liability)
	}
	if _, err := r.Append(Entry{Kind: KindBill, Project: id, Ref: "ra 2", On: today, Amount: 100}, today, clock); err == nil {
		t.Fatal("the same bill typed another way was accepted twice")
	}
}

// Replay order: a payment recorded late gives the same totals and interest as
// one recorded in date order.
func TestReplayOrderDoesNotChangeTheAnswer(t *testing.T) {
	build := func(order []int) Position {
		r := confirmed()
		id := project(t, r, RouteAdvance, "2026-03-01")
		must(t, r, Entry{Kind: KindEstimate, Project: id, Year: 1, Cost: rupees(10_00_000), DueOn: MustParseDate("2026-03-01"), Engineer: "E"})
		must(t, r, Entry{Kind: KindEstimate, Project: id, Year: 2, Cost: rupees(20_00_000), DueOn: MustParseDate("2026-09-01"), Engineer: "E"})
		pays := []Entry{
			{Kind: KindPayment, Project: id, How: HowPaid, On: MustParseDate("2026-04-10"), Amount: rupees(10_000), Ref: "A"},
			{Kind: KindPayment, Project: id, How: HowPaid, On: MustParseDate("2026-11-20"), Amount: rupees(15_000), Ref: "B"},
		}
		for _, i := range order {
			must(t, r, pays[i])
		}
		pos, _ := r.Position(id, today)
		return pos
	}
	a, b := build([]int{0, 1}), build([]int{1, 0})
	if a.Interest != b.Interest || a.Balance != b.Balance {
		t.Fatalf("in order: interest %d balance %d; late: interest %d balance %d", a.Interest, a.Balance, b.Interest, b.Balance)
	}
	// Year 1: 10,000 due 1 Mar, paid 10 Apr = 2 months → 200. Year 2: 20,000 due 1 Sep;
	// 15,000 paid 20 Nov = 3 months → 450; 5,000 open to 29 Dec = 4 months → 200.
	if a.Interest != rupees(850) {
		t.Fatalf("interest %d, want 850.00", a.Interest)
	}
}

// Failure mode 3: a few days late counted as no interest, or a broken month dropped.
func TestMonthsLateCountsPartOfAMonth(t *testing.T) {
	cases := []struct {
		due, paid string
		want      int
	}{
		{"2026-01-15", "2026-01-15", 0},
		{"2026-01-15", "2026-01-10", 0},
		{"2026-01-15", "2026-01-16", 1},
		{"2026-01-15", "2026-02-15", 1},
		{"2026-01-15", "2026-02-16", 2},
		{"2026-01-31", "2026-02-28", 1},
		{"2026-01-31", "2026-03-01", 2},
		{"2028-01-31", "2028-02-29", 1},
		{"2026-03-01", "2027-03-01", 12},
		{"2026-03-01", "2027-03-02", 13},
	}
	for _, c := range cases {
		if got := MonthsLate(MustParseDate(c.due), MustParseDate(c.paid)); got != c.want {
			t.Errorf("due %s paid %s: %d months, want %d", c.due, c.paid, got, c.want)
		}
	}
	// One day late on ₹1,59,500 at 1%: a full month, ₹1,595.
	if got := Interest(rupees(1_59_500), 1, 100); got != rupees(1_595) {
		t.Fatalf("interest %d", got)
	}
	// Rounded half up to the paisa: 1% of 0.50 is 0.005 → 0.01.
	if got := Interest(50, 1, 100); got != 1 {
		t.Fatalf("half-paisa interest %d, want 1", got)
	}
}

func TestOpenInterestRunsToAsOf(t *testing.T) {
	r := confirmed()
	id := project(t, r, RouteAdvance, "2026-10-01")
	must(t, r, Entry{Kind: KindEstimate, Project: id, Cost: rupees(10_00_000), DueOn: MustParseDate("2026-10-01"), Engineer: "E"})
	pos, _ := r.Position(id, today) // 29 Dec: 2 months and 28 days late = 3 months
	d := pos.Dues[0]
	if d.Status != "overdue" || d.OpenMonths != 3 || d.OpenInterest != rupees(300) {
		t.Fatalf("%+v", d)
	}
	// Interest paid is kept apart from cess: it does not reduce the cess owed.
	must(t, r, Entry{Kind: KindPayment, Project: id, How: HowInterest, On: today, Amount: rupees(300), Ref: "INT-1"})
	pos, _ = r.Position(id, today)
	if pos.Balance != rupees(10_000) || pos.InterestPaid != rupees(300) {
		t.Fatalf("balance %d interest paid %d", pos.Balance, pos.InterestPaid)
	}
}

// Failure mode 4: a deduction by the client read as paid in full, when it was
// short or never reached the Board.
func TestClientDeductionShortAndUnproven(t *testing.T) {
	r := confirmed()
	id := project(t, r, RouteDeducted, "2026-04-01")
	b := must(t, r, Entry{Kind: KindBill, Project: id, Ref: "RA-1", On: MustParseDate("2026-11-01"), Amount: rupees(12_34_567)})
	must(t, r, Entry{Kind: KindBill, Project: id, Ref: "RA-2", On: MustParseDate("2026-12-01"), Amount: rupees(5_00_000)})
	pay := must(t, r, Entry{Kind: KindPayment, Project: id, How: HowDeducted, Target: b.Seq, On: MustParseDate("2026-11-20"), Amount: rupees(12_000), Ref: "PA-77"})
	pos, _ := r.Position(id, today)
	// 1% of 12,34,567.00 = 12,345.67; deducted 12,000 → short 345.67
	if pos.Bills[0].Short != 34567 || !strings.Contains(pos.Bills[0].Flags[0].Text, "₹345.67") {
		t.Fatalf("short %d %+v", pos.Bills[0].Short, pos.Bills[0].Flags)
	}
	if pos.Bills[1].Flags[0].Level != "bad" {
		t.Fatal("a bill with no deduction is not flagged")
	}
	// Review: with no self-assessment (the deducted route needs none) the due must not tell the user to revise one.
	if len(pos.Dues) != 1 || strings.Contains(pos.Dues[0].Label, "self-assessment") {
		t.Fatalf("deducted-route due is labelled as above a self-assessment: %+v", pos.Dues)
	}
	if pos.NoProof != rupees(12_000) || !hasNote(pos.Notes, "no proof yet") {
		t.Fatal("an unproven deduction is not flagged")
	}
	alerts := r.Alerts(today)
	found := false
	for _, a := range alerts {
		if strings.Contains(a.What, "proof") && a.DueOn == MustParseDate("2026-12-20") && a.Status == "overdue" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no overdue proof alert at deduction + 30 days: %+v", alerts)
	}
	must(t, r, Entry{Kind: KindProof, Project: id, Target: pay.Seq, On: MustParseDate("2026-12-10"), Ref: "BRD-9"})
	pos, _ = r.Position(id, today)
	if pos.NoProof != 0 {
		t.Fatal("proof did not clear the flag")
	}
	if _, err := r.Append(Entry{Kind: KindWithdraw, Project: id, Target: b.Seq, Note: "x"}, today, clock); err == nil {
		t.Fatal("a bill with a deduction against it was withdrawn, orphaning the payment")
	}
}

// Failure mode 5: central figures used for a State whose rules differ, or a
// corrected rate that leaves old entries counted at the old one.
func TestUnconfirmedFiguresBlockAndStaleEntriesAreNamed(t *testing.T) {
	r := New()
	p, _ := r.AddProject(Project{Name: "X"})
	if _, err := r.Append(Entry{Kind: KindBill, Project: p.ID, Ref: "RA-1", On: today, Amount: 100}, today, clock); err == nil || !strings.Contains(err.Error(), "confirm the figures") {
		t.Fatalf("a bill was priced on unconfirmed figures: %v", err)
	}
	r = confirmed()
	id := project(t, r, RouteAdvance, "2026-06-01")
	bill := must(t, r, Entry{Kind: KindBill, Project: id, Ref: "RA-1", On: today, Amount: rupees(1_00_000)})
	r.Figures.CessBP = 150
	pos, _ := r.Position(id, today)
	if pos.Bills[0].Cess != rupees(1_000) {
		t.Fatal("a figure change re-priced an existing entry")
	}
	stale := r.Stale()
	if len(stale) != 1 || stale[0].Seq != bill.Seq || len(pos.Draft) == 0 {
		t.Fatalf("the entry at the old rate is not named: %+v %+v", stale, pos.Draft)
	}
	ws, _ := r.ProjectWorksheet(id, "payment", today)
	if len(ws.Draft) == 0 {
		t.Fatal("a worksheet with an entry at the old rate is not stamped draft")
	}
	if err := (Figures{CessBP: 300}).Validate(); err == nil {
		t.Fatal("a 3% cess rate was accepted")
	}
	f := DefaultFigures()
	g := f
	g.Confirmed, g.ConfirmedBy = true, "x"
	if !f.SameNumbers(g) {
		t.Fatal("confirmation alone counted as a figure change")
	}
	g.XVDays = 45
	if f.SameNumbers(g) {
		t.Fatal("a period change did not count as a figure change")
	}
}

// Failure mode 6: a scope exclusion shown as a verdict, or a worker shown as
// eligible on figures that are wrong or typed twice.
func TestScopeIsNeverAVerdict(t *testing.T) {
	check := func(workers int, own bool, cost int64) []Flag {
		r := confirmed()
		p, _ := r.AddProject(Project{Name: "H"})
		must(t, r, Entry{Kind: KindFacts, Project: p.ID, Facts: &Facts{Route: RouteAdvance, MaxWorkers: workers, OwnResidence: own, Commenced: today}})
		if cost > 0 {
			must(t, r, Entry{Kind: KindEstimate, Project: p.ID, Cost: cost, DueOn: today, Engineer: "E"})
		}
		pos, _ := r.Position(p.ID, today)
		for _, f := range pos.Scope {
			if strings.Contains(strings.ToLower(f.Text), "exempt") {
				t.Fatalf("a scope note claims an exemption: %s", f.Text)
			}
		}
		return pos.Scope
	}
	if s := check(9, false, 0); s[0].Level != "warn" || !strings.Contains(s[0].Text, "confirm with the assessing officer") {
		t.Fatalf("9 workers: %+v", s)
	}
	if s := check(10, false, 0); s[0].Level != "info" || !strings.Contains(s[0].Text, "does not apply") {
		t.Fatalf("10 workers: %+v", s)
	}
	if s := check(20, true, rupees(50_00_000)); s[1].Level != "warn" {
		t.Fatalf("own home at exactly ₹50 lakh: %+v", s)
	}
	if s := check(20, true, rupees(50_00_000)+1); s[1].Level != "info" || !strings.Contains(s[1].Text, "does not reach") {
		t.Fatalf("own home a paisa over ₹50 lakh: %+v", s)
	}
}

func TestVerhoeffAndAadhaar(t *testing.T) {
	if VerhoeffDigit("236") != 3 || !VerhoeffValid("2363") || VerhoeffValid("2364") {
		t.Fatal("Verhoeff fails the textbook example 236 → 3")
	}
	base := "23412341234"
	good := base + string(rune('0'+VerhoeffDigit(base)))
	if _, err := ParseAadhaar(good[:4] + " " + good[4:8] + " " + good[8:]); err != nil {
		t.Fatalf("a valid number with spaces was refused: %v", err)
	}
	for i := 0; i < 12; i++ { // every single-digit typo is caught
		b := []byte(good)
		b[i] = '0' + (b[i]-'0'+1)%10
		if _, err := ParseAadhaar(string(b)); err == nil && b[0] != '0' && b[0] != '1' {
			t.Errorf("typo at %d passed: %s", i, b)
		}
	}
	for i := 0; i < 11; i++ { // every swap of neighbours is caught
		b := []byte(good)
		if b[i] == b[i+1] {
			continue
		}
		b[i], b[i+1] = b[i+1], b[i]
		if _, err := ParseAadhaar(string(b)); err == nil {
			t.Errorf("swap at %d passed: %s", i, b)
		}
	}
	if _, err := ParseAadhaar("1" + good[1:]); err == nil {
		t.Fatal("a number starting with 1 was accepted")
	}
	if MaskAadhaar(good) != "XXXX XXXX "+good[8:] {
		t.Fatal(MaskAadhaar(good))
	}
}

func aadhaar(base string) string { return base + string(rune('0'+VerhoeffDigit(base))) }

func TestWorkerRegistrationChecksAndLookAlikes(t *testing.T) {
	r := confirmed()
	w := func(name, a, born string, days int) Entry {
		return Entry{Kind: KindWorker, Worker: &Worker{Name: name, Trade: "Mason", Aadhaar: aadhaar(a), Born: MustParseDate(born), DailyWage: rupees(750), DaysWorked: days, DaysAsOn: today}}
	}
	must(t, r, w("Asha Rao", "23412341234", "1990-05-01", 120))
	if _, err := r.Append(w("Someone Else", "23412341234", "1991-01-01", 100), today, clock); err == nil {
		t.Fatal("a second worker with the same Aadhaar was accepted")
	}
	must(t, r, w("A. Rao", "34523452345", "1990-05-01", 120)) // folds to "arao", not "asharao": no look-alike
	must(t, r, w("asha  rao.", "45634563456", "1990-05-01", 120))
	must(t, r, w("Young", "56745674567", "2008-12-30", 200)) // 17 on 29 Dec 2026, 18 tomorrow
	must(t, r, w("Sixty", "67856785678", "1966-12-29", 200)) // 60 today
	must(t, r, w("Short", "78967896789", "1990-01-01", 89))
	lines := r.Workers(today)
	by := map[string]WorkerLine{}
	for _, l := range lines {
		by[l.Name] = l
	}
	if !by["Asha Rao"].Meets || by["Young"].Meets || by["Sixty"].Meets || by["Short"].Meets {
		t.Fatalf("s. 106 boundaries wrong: %+v", lines)
	}
	if checks, ok := Registration(*mustWorker(t, r, by["Young"].Root), MustParseDate("2026-12-30")); !ok {
		t.Fatalf("an 18th birthday does not meet the age condition: %+v", checks)
	}
	look := 0
	for _, f := range by["Asha Rao"].Flags {
		if strings.HasPrefix(f.Text, "Looks like asha  rao.") {
			look++
		}
	}
	if look != 1 {
		t.Fatalf("look-alike not shown: %+v", by["Asha Rao"].Flags)
	}
	for _, l := range lines {
		if strings.Contains(l.Aadhaar, "2341234") {
			t.Fatal("a full Aadhaar number left the register in the list")
		}
	}
	ws, _ := r.WorkerWorksheet(by["Asha Rao"].Root, today)
	raw, _ := json.Marshal(ws)
	if !strings.Contains(string(raw), "2341 2341") {
		t.Fatal("the registration sheet does not carry the full number")
	}
	reg := 0
	for _, a := range r.Alerts(today) {
		if strings.HasPrefix(a.What, "Register ") {
			reg++
		}
	}
	if reg != 3 { // Asha Rao, A. Rao and asha rao. meet s. 106; the other three do not
		t.Fatalf("%d registration alerts, want 3", reg)
	}
}

func mustWorker(t *testing.T, r *Register, root int) *Worker {
	e, ok := r.WorkerByRoot(root)
	if !ok {
		t.Fatal("worker not found")
	}
	return e.Worker
}

func TestDeadlinesAreDatedOrSayUndated(t *testing.T) {
	r := confirmed()
	p, _ := r.AddProject(Project{Name: "No facts"})
	_ = p
	id := project(t, r, RouteAdvance, "2026-11-10")
	must(t, r, Entry{Kind: KindCompletion, Project: id, On: MustParseDate("2026-12-01")})
	alerts := r.Alerts(today)
	// 10 Nov + 60 = 9 Jan, 11 days away (inside the 30-day look-ahead); 1 Dec + 60 = 30 Jan, 32 days away.
	want := map[string][2]string{"Form XV": {"2027-01-09", "soon"}, "Form XVIII": {"2027-01-30", "later"}}
	for form, due := range want {
		ok := false
		for _, a := range alerts {
			if a.ProjectID == id && strings.Contains(a.What, form+",") && a.DueOn.String() == due[0] && a.Status == due[1] {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s not due %s: %+v", form, due, alerts)
		}
	}
	undated := false
	for _, a := range alerts {
		if a.Project == "No facts" && a.Status == "undated" {
			undated = true
		}
	}
	if !undated {
		t.Fatal("a project with no commencement date left its Form XV out instead of listing it undated")
	}
	must(t, r, Entry{Kind: KindFiled, Project: id, Form: "XVIII", On: MustParseDate("2026-12-20")})
	for _, a := range r.Alerts(today) {
		if a.ProjectID == id && strings.Contains(a.What, "XVIII") && a.Status != "done" {
			t.Fatal("a filed form is still shown as to do")
		}
	}
}

func TestNoBackDatingOrFutureEvents(t *testing.T) {
	r := confirmed()
	id := project(t, r, RouteAdvance, "2026-06-01")
	if _, err := r.Append(Entry{Kind: KindPayment, Project: id, How: HowPaid, On: MustParseDate("2026-12-30"), Amount: 1, Ref: "x"}, today, clock); err == nil {
		t.Fatal("a payment dated tomorrow was accepted")
	}
	if _, err := r.Append(Entry{Kind: KindCompletion, Project: id, On: MustParseDate("2026-05-01")}, today, clock); err == nil {
		t.Fatal("completion before commencement was accepted")
	}
	e := must(t, r, Entry{Kind: KindPayment, Project: id, How: HowPaid, On: today, Amount: 1, Ref: "x"})
	if !e.RecordedAt.Equal(clock) {
		t.Fatal("recording time is not the clock's")
	}
}

func TestWorksheetsFollowTheGazetteItems(t *testing.T) {
	r := confirmed()
	r.Employer = Employer{Establishment: "Shree Builders", Address: "12 MG Road", Name: "S. Kumar"}
	id := project(t, r, RouteAdvance, "2025-06-01")
	must(t, r, Entry{Kind: KindEstimate, Project: id, Year: 1, Cost: rupees(10_00_000), DueOn: MustParseDate("2025-06-01"), Engineer: "E"})
	must(t, r, Entry{Kind: KindPayment, Project: id, How: HowPaid, On: MustParseDate("2025-05-20"), Amount: rupees(10_000), Ref: "A"})
	must(t, r, Entry{Kind: KindPayment, Project: id, How: HowPaid, On: MustParseDate("2026-07-01"), Amount: rupees(5_000), Ref: "B"})
	ws, err := r.ProjectWorksheet(id, "XVI", today)
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]string{}
	for _, row := range ws.Rows {
		items[row.No] = row.Value
	}
	if items["13"] != "₹10,000.00" || items["14.2"] != "₹5,000.00" || items["15"] != "₹15,000.00" {
		t.Fatalf("items 13-15: %+v", items)
	}
	if !strings.Contains(ws.Layout, "Working sheet") || !strings.Contains(ws.Layout, "files nothing") {
		t.Fatal("the sheet does not say it is a working sheet")
	}
	pos, _ := r.Position(id, today)
	if !hasNote(pos.Notes, "before the Labour Codes") {
		t.Fatal("work begun before 21 Nov 2025 is not marked")
	}
	if _, err := r.ProjectWorksheet(id, "XVIII", today); err == nil {
		t.Fatal("a completion return was built with no completion date")
	}
}

func TestCheckRefusesABrokenLog(t *testing.T) {
	r := confirmed()
	id := project(t, r, RouteAdvance, "2026-06-01")
	must(t, r, Entry{Kind: KindBill, Project: id, Ref: "RA-1", On: today, Amount: 100})
	if err := r.Check(); err != nil {
		t.Fatal(err)
	}
	r.Entries[1].Seq = 7
	if err := r.Check(); err == nil {
		t.Fatal("a renumbered entry passed the check")
	}
}

func hasNote(fs []Flag, part string) bool {
	for _, f := range fs {
		if strings.Contains(f.Text, part) {
			return true
		}
	}
	return false
}

func TestWorkerCorrectionKeepsAadhaarAndWithdrawalReloads(t *testing.T) {
	r := confirmed()
	first := must(t, r, Entry{Kind: KindWorker, Worker: &Worker{Name: "Ravi", Trade: "Helper", Aadhaar: aadhaar("23412341234"), Born: MustParseDate("1995-01-01"), DailyWage: rupees(600), DaysWorked: 50, DaysAsOn: today}})
	fixed := must(t, r, Entry{Kind: KindWorker, Supersedes: first.Seq, Worker: &Worker{Name: "Ravi Kumar", Trade: "Helper", Born: MustParseDate("1995-01-01"), DailyWage: rupees(650), DaysWorked: 95, DaysAsOn: today}})
	if fixed.Worker.Aadhaar != first.Worker.Aadhaar {
		t.Fatal("a correction with the Aadhaar left empty lost the number")
	}
	lines := r.Workers(today)
	if len(lines) != 1 || lines[0].Name != "Ravi Kumar" || lines[0].DailyWage != rupees(650) || !lines[0].Meets {
		t.Fatalf("%+v", lines)
	}
	must(t, r, Entry{Kind: KindWithdraw, Target: fixed.Seq, Note: "typed in error"})
	if len(r.Workers(today)) != 0 {
		t.Fatal("withdrawn worker still listed")
	}
	if err := r.Check(); err != nil {
		t.Fatalf("a register with a worker withdrawal fails its own load check: %v", err)
	}
}

// Review: s. 2(6) reaches the own residence of "an individual or group of
// individuals"; the note said only "an individual's".
func TestOwnResidenceNoteNamesAGroup(t *testing.T) {
	r := confirmed()
	p, _ := r.AddProject(Project{Name: "Home"})
	must(t, r, Entry{Kind: KindFacts, Project: p.ID, Facts: &Facts{Commenced: MustParseDate("2026-04-01"), Route: RouteAdvance, OwnResidence: true}})
	must(t, r, Entry{Kind: KindEstimate, Project: p.ID, Cost: rupees(45_00_000), DueOn: MustParseDate("2026-04-01")})
	pos, _ := r.Position(p.ID, today)
	if !hasNote(pos.Scope, "individual or group of individuals") {
		t.Fatalf("own-residence note: %+v", pos.Scope)
	}
}

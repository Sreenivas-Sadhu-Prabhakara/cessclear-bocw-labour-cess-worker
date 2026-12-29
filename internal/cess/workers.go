package cess

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Verhoeff tables. Aadhaar numbers carry a Verhoeff check digit as their last
// digit, which catches every single-digit typo and every swap of two
// neighbouring digits.
var (
	vD = [10][10]int{
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 2, 3, 4, 0, 6, 7, 8, 9, 5}, {2, 3, 4, 0, 1, 7, 8, 9, 5, 6},
		{3, 4, 0, 1, 2, 8, 9, 5, 6, 7}, {4, 0, 1, 2, 3, 9, 5, 6, 7, 8}, {5, 9, 8, 7, 6, 0, 4, 3, 2, 1},
		{6, 5, 9, 8, 7, 1, 0, 4, 3, 2}, {7, 6, 5, 9, 8, 2, 1, 0, 4, 3}, {8, 7, 6, 5, 9, 3, 2, 1, 0, 4},
		{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}}
	vP = [8][10]int{
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 5, 7, 6, 2, 8, 3, 0, 9, 4}, {5, 8, 0, 3, 7, 9, 6, 1, 4, 2},
		{8, 9, 1, 6, 0, 4, 3, 5, 2, 7}, {9, 4, 5, 3, 1, 2, 6, 8, 7, 0}, {4, 2, 8, 6, 5, 7, 3, 9, 0, 1},
		{2, 7, 9, 3, 8, 0, 6, 4, 1, 5}, {7, 0, 4, 6, 9, 1, 3, 2, 5, 8}}
	vInv = [10]int{0, 4, 3, 2, 1, 5, 6, 7, 8, 9}
)

// VerhoeffValid reports whether a digit string ends in a correct Verhoeff check digit.
func VerhoeffValid(digits string) bool {
	c := 0
	for i := 0; i < len(digits); i++ {
		d := digits[len(digits)-1-i]
		if d < '0' || d > '9' {
			return false
		}
		c = vD[c][vP[i%8][d-'0']]
	}
	return c == 0 && digits != ""
}

// VerhoeffDigit is the check digit to append to a digit string.
func VerhoeffDigit(digits string) int {
	c := 0
	for i := 0; i < len(digits); i++ {
		c = vD[c][vP[(i+1)%8][digits[len(digits)-1-i]-'0']]
	}
	return vInv[c]
}

// ParseAadhaar reads a typed Aadhaar number: twelve digits, spaces or hyphens
// allowed between them, not starting with 0 or 1, with a valid check digit.
func ParseAadhaar(raw string) (string, error) {
	s := strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(raw))
	if len(s) != 12 || !allDigits(s) {
		return "", errors.New("an Aadhaar number has exactly 12 digits")
	}
	if s[0] == '0' || s[0] == '1' {
		return "", errors.New("an Aadhaar number does not begin with 0 or 1: check the number on the card")
	}
	if !VerhoeffValid(s) {
		return "", errors.New("that Aadhaar number fails its check digit, so at least one digit is mistyped: check it against the card")
	}
	return s, nil
}

// MaskAadhaar shows only the last four digits.
func MaskAadhaar(a string) string {
	if len(a) != 12 {
		return "XXXX XXXX XXXX"
	}
	return "XXXX XXXX " + a[8:]
}

// FullAadhaar groups the twelve digits in fours, for the registration worksheet only.
func FullAadhaar(a string) string {
	if len(a) != 12 {
		return a
	}
	return a[:4] + " " + a[4:8] + " " + a[8:]
}

func cleanWorker(w Worker, today Date) (Worker, error) {
	w.Name, w.Trade, w.Address, w.BoardReg = strings.TrimSpace(w.Name), strings.TrimSpace(w.Trade), strings.TrimSpace(w.Address), strings.TrimSpace(w.BoardReg)
	if w.Name == "" || w.Trade == "" {
		return w, errors.New("give the worker's name and trade")
	}
	if len(w.Name) > maxText || len(w.Trade) > maxText || len(w.Address) > 600 || len(w.BoardReg) > maxText {
		return w, errors.New("a name, trade, address or registration number is too long")
	}
	a, err := ParseAadhaar(w.Aadhaar)
	if err != nil {
		return w, err
	}
	w.Aadhaar = a
	if w.Born.Zero() || !w.Born.Before(today) {
		return w, errors.New("give the date of birth, before today")
	}
	if Age(w.Born, today) > 100 {
		return w, errors.New("that date of birth makes the worker over 100: check the year")
	}
	if w.DailyWage <= 0 || w.DailyWage > 1_00_000_00 {
		return w, errors.New("give the daily wage, more than nothing and at most ₹1,00,000")
	}
	if w.DaysWorked < 0 || w.DaysWorked > 366 {
		return w, errors.New("days of building work in the preceding 12 months must be between 0 and 366")
	}
	if w.DaysAsOn.Zero() || w.DaysAsOn.After(today) {
		return w, errors.New("give the date the days count was worked out on, not after today")
	}
	if (w.BoardReg == "") != w.BoardRegOn.Zero() {
		return w, errors.New("give both the Board registration number and its date, or neither")
	}
	if !w.BoardRegOn.Zero() && w.BoardRegOn.After(today) {
		return w, errors.New("the Board registration date is after today")
	}
	if !w.LeftOn.Zero() && w.LeftOn.After(today) {
		return w, errors.New("the date the worker left is after today")
	}
	return w, nil
}

// Age is completed years on a day.
func Age(born, on Date) int {
	a := on.Year - born.Year
	if on.Month < born.Month || (on.Month == born.Month && on.Day < born.Day) {
		a--
	}
	return a
}

// WorkerLine is one worker as the register shows it.
type WorkerLine struct {
	Seq        int    `json:"seq"`
	Root       int    `json:"root"`
	Name       string `json:"name"`
	Trade      string `json:"trade"`
	Aadhaar    string `json:"aadhaar"` // masked
	Born       Date   `json:"born"`
	Age        int    `json:"age"`
	DailyWage  int64  `json:"dailyWage"`
	DaysWorked int    `json:"daysWorked"`
	DaysAsOn   Date   `json:"daysAsOn"`
	BoardReg   string `json:"boardReg"`
	BoardRegOn Date   `json:"boardRegOn"`
	LeftOn     Date   `json:"leftOn"`
	Address    string `json:"address"`
	Note       string `json:"note"`
	// Checks is the s.106 test, condition by condition, never a bare yes or no.
	Checks []Check `json:"checks"`
	Meets  bool    `json:"meets"`
	Flags  []Flag  `json:"flags"`
}

// Check is one condition of a rule, with what was found.
type Check struct {
	Rule  string `json:"rule"`
	Found string `json:"found"`
	OK    bool   `json:"ok"`
}

// Flag is a message about a line, with a level: bad, warn, info or ok.
type Flag struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Registration works through s. 106 of the Code for one worker on a day. It
// says whether the figures typed meet each condition; it does not register
// anyone, and the Board's officer decides.
func Registration(w Worker, on Date) ([]Check, bool) {
	age := Age(w.Born, on)
	checks := []Check{
		{"has completed 18 years of age (s. 106)", fmt.Sprintf("%d years old on %s", age, on), age >= 18},
		{"has not completed 60 years of age (s. 106)", fmt.Sprintf("%d years old on %s", age, on), age < 60},
		{"engaged in building or other construction work for not less than 90 days in the preceding 12 months (s. 106)",
			fmt.Sprintf("%d days, as you worked it out on %s", w.DaysWorked, w.DaysAsOn), w.DaysWorked >= 90},
	}
	meets := true
	for _, c := range checks {
		meets = meets && c.OK
	}
	return checks, meets
}

// Workers is the worker register on a day, with each worker's s. 106 checks
// and any look-alike: two workers whose names fold to the same letters and
// who share a date of birth are probably one person typed twice.
func (r *Register) Workers(on Date) []WorkerLine {
	out := []WorkerLine{}
	for _, e := range r.Effective("") {
		if e.Kind != KindWorker || e.Worker == nil {
			continue
		}
		w := *e.Worker
		checks, meets := Registration(w, on)
		l := WorkerLine{Seq: e.Seq, Root: r.Root(e.Seq), Name: w.Name, Trade: w.Trade, Aadhaar: MaskAadhaar(w.Aadhaar), Born: w.Born,
			Age: Age(w.Born, on), DailyWage: w.DailyWage, DaysWorked: w.DaysWorked, DaysAsOn: w.DaysAsOn, BoardReg: w.BoardReg,
			BoardRegOn: w.BoardRegOn, LeftOn: w.LeftOn, Address: w.Address, Note: e.Note, Checks: checks, Meets: meets, Flags: []Flag{}}
		switch {
		case w.BoardReg != "" && l.Age >= 60:
			l.Flags = append(l.Flags, Flag{"warn", "Registered, and now 60 or over: s. 107(1) says a beneficiary ceases to be one at 60; s. 107(2) keeps benefits for one registered three years in a row before 60. Tell the Board."})
		case w.BoardReg != "":
			l.Flags = append(l.Flags, Flag{"ok", fmt.Sprintf("Registered with the Board as %s on %s.", w.BoardReg, w.BoardRegOn)})
		case !w.LeftOn.Zero():
			l.Flags = append(l.Flags, Flag{"info", fmt.Sprintf("Left on %s and not registered.", w.LeftOn)})
		case meets:
			l.Flags = append(l.Flags, Flag{"bad", "Not registered with the State Board, and the figures you typed meet every condition of s. 106: prepare the registration sheet."})
		default:
			l.Flags = append(l.Flags, Flag{"info", "Not registered. On the figures you typed, a condition of s. 106 is not met yet (see the checks)."})
		}
		if !w.DaysAsOn.Zero() && DaysBetween(w.DaysAsOn, on) > 30 && w.BoardReg == "" {
			l.Flags = append(l.Flags, Flag{"warn", fmt.Sprintf("The days count is from %s, more than 30 days ago (this tool's own prompt): work it out again before you apply.", w.DaysAsOn)})
		}
		out = append(out, l)
	}
	for i := range out {
		for j := range out {
			if i != j && Fold(out[i].Name) == Fold(out[j].Name) && out[i].Born == out[j].Born {
				out[i].Flags = append(out[i].Flags, Flag{"warn", fmt.Sprintf("Looks like %s (entry #%d): same name once spaces and punctuation are removed, same date of birth, different Aadhaar. One of them may be mistyped.", out[j].Name, out[j].Seq)})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// WorkerByRoot finds the current version of a worker.
func (r *Register) WorkerByRoot(root int) (Entry, bool) {
	for _, e := range r.Effective("") {
		if e.Kind == KindWorker && r.Root(e.Seq) == root {
			return e, true
		}
	}
	return Entry{}, false
}

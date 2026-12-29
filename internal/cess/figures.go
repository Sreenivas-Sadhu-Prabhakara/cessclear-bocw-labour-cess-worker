package cess

import (
	"errors"
	"fmt"
	"strings"
)

// Figures are every statutory number this tool works with, in one place. The
// defaults are the central ones, read from the Gazette text of the Code on
// Social Security, 2020 and the Social Security (Central) Rules, 2026. Those
// rules bind central-sphere work; a State that has made its own rules may use
// other form numbers, periods or an interest rate. So nothing that works out
// cess or interest can be recorded until the operator has confirmed these
// figures for the State the work is in (Register.Append refuses it), and every
// worksheet is stamped DRAFT while they are unconfirmed.
type Figures struct {
	State      string `json:"state"`
	CessBP     int    `json:"cessBP"`     // share of the cost of construction, in basis points
	InterestBP int    `json:"interestBP"` // per month or part of a month, in basis points

	XVDays       int `json:"xvDays"`       // Form XV after commencement or first payment
	XVIIDays     int `json:"xviiDays"`     // Form XVII after a stoppage or reduction
	XVIIIDays    int `json:"xviiiDays"`    // Form XVIII after completion
	FinalPayDays int `json:"finalPayDays"` // final self-assessed cess after completion
	DepositDays  int `json:"depositDays"`  // a government or PSU client deposits what it deducted
	AppealDays   int `json:"appealDays"`   // Form XIX after receiving an order

	ScrutinyAbove int64 `json:"scrutinyAbove"` // paise: self-assessed cess above this is scrutinised
	OwnHomeLimit  int64 `json:"ownHomeLimit"`  // paise: own-residence work up to this is outside the definition
	MinWorkers    int   `json:"minWorkers"`    // work employing fewer than this is outside the definition

	FormXV    string `json:"formXV"`
	FormXVI   string `json:"formXVI"`
	FormXVII  string `json:"formXVII"`
	FormXVIII string `json:"formXVIII"`
	FormXIX   string `json:"formXIX"`

	AlertDays int `json:"alertDays"` // this tool's own look-ahead, not a rule

	Confirmed   bool   `json:"confirmed"`
	ConfirmedOn Date   `json:"confirmedOn"`
	ConfirmedBy string `json:"confirmedBy"`
}

// CentralSphere is the State setting for work under the central rules.
const CentralSphere = "Central sphere"

// DefaultFigures are the central figures, unconfirmed and with no State.
func DefaultFigures() Figures {
	return Figures{
		CessBP: 100, InterestBP: 100,
		XVDays: 60, XVIIDays: 60, XVIIIDays: 60, FinalPayDays: 60, DepositDays: 30, AppealDays: 90,
		ScrutinyAbove: 10_00_000_00, OwnHomeLimit: 50_00_000_00, MinWorkers: 10,
		FormXV: "Form XV", FormXVI: "Form XVI", FormXVII: "Form XVII", FormXVIII: "Form XVIII", FormXIX: "Form XIX",
		AlertDays: 30,
	}
}

// Code is where the central figures come from.
const (
	SrcRules = "https://prsindia.org/files/bills_acts/bills_parliament/2026/Social_Security_(Central)_Rules_2026.pdf"
	SrcCode  = "https://prsindia.org/files/bills_acts/acts_parliament/2020/Code%20On%20Social%20Security,%202020.pdf"
	SrcRate  = "https://www.cyrilshroff.com/wp-content/uploads/2026/05/Client-Alert-Labour-Codes-Implementation-of-Rules.pdf"
)

// Source says where one default figure comes from.
type Source struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
	Rule  string `json:"rule"`
	URL   string `json:"url"`
	From  string `json:"from"`
}

// Sources lists the provenance of every default, for the interface and the README.
func Sources() []Source {
	return []Source{
		{"cessBP", "Cess rate", "1% of the cost of construction", "Code on Social Security 2020, s. 100(1) (1% to 2%, as notified); rate notified by S.O. 2322(E)", SrcRate, "2026-05-09"},
		{"base", "What the cost leaves out", "cost of land; compensation paid or payable to an employee under Chapter VII", "Code, s. 100(1) Explanation", SrcCode, "2025-11-21"},
		{"interestBP", "Interest on late cess", "1% per month or part of a month", "Social Security (Central) Rules 2026, rule 42(2)", SrcRules, "2026-05-08"},
		{"xvDays", "Form XV, information about the work", "within 60 days of commencement or payment of cess", "rule 41(1)(a)", SrcRules, "2026-05-08"},
		{"xviiDays", "Form XVII, stoppage or reduction", "within 60 days of the stoppage or reduction", "rule 41(2)(e)", SrcRules, "2026-05-08"},
		{"xviiiDays", "Form XVIII, completion return", "within 60 days of each completed project", "rule 41(2)(f)", SrcRules, "2026-05-08"},
		{"finalPayDays", "Final cess on self-assessment", "within 60 days of completion, adjusting the advance", "Code, s. 103(1)", SrcCode, "2025-11-21"},
		{"depositDays", "Government or PSU client deposits deducted cess", "within 30 days of the deduction", "rule 41(2)(d)", SrcRules, "2026-05-08"},
		{"appealDays", "Form XIX, appeal", "within 90 days of receiving the order", "rule 44(1)", SrcRules, "2026-05-08"},
		{"scrutinyAbove", "Officer's scrutiny of the return", "only where self-assessed cess exceeds ₹10 lakh", "rule 41(4)(a), first proviso", SrcRules, "2026-05-08"},
		{"ownHomeLimit", "Own-residence work outside the definition", "total cost not over ₹50 lakh (or a higher notified amount)", "Code, s. 2(6)", SrcCode, "2025-11-21"},
		{"minWorkers", "Small work outside the definition", "work employing less than ten workers in the preceding twelve months", "Code, s. 2(6)", SrcCode, "2025-11-21"},
		{"forms", "Form numbers XV to XIX", "the central numbers; a State's final rules may number them differently", "rules 41 and 44", SrcRules, "2026-05-08"},
		{"registration", "Registration of building workers", "18 or over, under 60, and 90 days of building work in the preceding 12 months", "Code, s. 106", SrcCode, "2025-11-21"},
	}
}

// LabourCodesFrom is the day the four Labour Codes came into force and the
// BOCW Act 1996 and BOCW Welfare Cess Act 1996 were repealed.
var LabourCodesFrom = Date{Year: 2025, Month: 11, Day: 21}

// States are the places this tool can be set to: the central sphere, then the
// 28 States and 8 Union Territories.
func States() []string {
	return []string{CentralSphere,
		"Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chhattisgarh", "Goa", "Gujarat", "Haryana",
		"Himachal Pradesh", "Jharkhand", "Karnataka", "Kerala", "Madhya Pradesh", "Maharashtra", "Manipur",
		"Meghalaya", "Mizoram", "Nagaland", "Odisha", "Punjab", "Rajasthan", "Sikkim", "Tamil Nadu", "Telangana",
		"Tripura", "Uttar Pradesh", "Uttarakhand", "West Bengal",
		"Andaman and Nicobar Islands", "Chandigarh", "Dadra and Nagar Haveli and Daman and Diu", "Delhi",
		"Jammu and Kashmir", "Ladakh", "Lakshadweep", "Puducherry"}
}

func knownState(s string) bool {
	for _, k := range States() {
		if k == s {
			return true
		}
	}
	return false
}

// Validate checks the figures on their own.
func (f Figures) Validate() error {
	if f.State != "" && !knownState(f.State) {
		return fmt.Errorf("%q is not a State or Union Territory this tool knows", f.State)
	}
	if f.CessBP < 100 || f.CessBP > 200 {
		return errors.New("the cess rate must be between 1% and 2%: section 100(1) of the Code allows no other")
	}
	if f.InterestBP < 0 || f.InterestBP > 1000 {
		return errors.New("the interest rate must be between 0% and 10% a month")
	}
	for _, d := range []struct {
		n    int
		what string
	}{{f.XVDays, "Form XV"}, {f.XVIIDays, "Form XVII"}, {f.XVIIIDays, "Form XVIII"}, {f.FinalPayDays, "final cess"},
		{f.DepositDays, "client deposit"}, {f.AppealDays, "appeal"}} {
		if d.n < 1 || d.n > 365 {
			return fmt.Errorf("the %s period must be between 1 and 365 days", d.what)
		}
	}
	if f.AlertDays < 1 || f.AlertDays > 365 {
		return errors.New("the look-ahead must be between 1 and 365 days")
	}
	if f.ScrutinyAbove < 0 || f.OwnHomeLimit < 0 || f.ScrutinyAbove > MaxAmount || f.OwnHomeLimit > MaxAmount {
		return errors.New("an amount in the figures is out of range")
	}
	if f.MinWorkers < 1 || f.MinWorkers > 10000 {
		return errors.New("the worker count must be between 1 and 10,000")
	}
	for _, l := range []string{f.FormXV, f.FormXVI, f.FormXVII, f.FormXVIII, f.FormXIX} {
		if strings.TrimSpace(l) == "" || len(l) > 60 {
			return errors.New("every form needs a name of at most 60 characters")
		}
	}
	if f.Confirmed && (f.State == "" || strings.TrimSpace(f.ConfirmedBy) == "") {
		return errors.New("to confirm the figures, choose the State and give your name")
	}
	return nil
}

// SameNumbers reports whether two sets of figures carry the same numbers and
// labels, ignoring who confirmed them. A change to any of these needs a fresh
// confirmation.
func (f Figures) SameNumbers(o Figures) bool {
	f.Confirmed, f.ConfirmedOn, f.ConfirmedBy = false, Date{}, ""
	o.Confirmed, o.ConfirmedOn, o.ConfirmedBy = false, Date{}, ""
	f.AlertDays, o.AlertDays = 0, 0 // the look-ahead is the tool's own, not a rule
	return f == o
}

// Label returns the State's name for a form, given its central number.
func (f Figures) Label(form string) string {
	switch form {
	case "XV":
		return f.FormXV
	case "XVI":
		return f.FormXVI
	case "XVII":
		return f.FormXVII
	case "XVIII":
		return f.FormXVIII
	case "XIX":
		return f.FormXIX
	}
	return form
}

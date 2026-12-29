package cess

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Register is everything the tool keeps: who the employer is, the figures it
// works with, the projects, and one append-only list of entries. Nothing in
// Entries is ever edited or deleted. A correction is a new entry that names
// the one it replaces; a withdrawal is a new entry that takes one out of the
// count. Every total is worked out by replaying the entries, never stored.
type Register struct {
	Employer Employer  `json:"employer"`
	Figures  Figures   `json:"figures"`
	Projects []Project `json:"projects"`
	Entries  []Entry   `json:"entries"`
}

// Employer heads every worksheet.
type Employer struct {
	Establishment string `json:"establishment"`
	Address       string `json:"address"`
	Name          string `json:"name"`
	Authorised    string `json:"authorised"`
	Mobile        string `json:"mobile"`
	Email         string `json:"email"`
}

// Project is the label for one work. What the work is, when it began and how
// the cess is collected are entries (facts), so they keep a history.
type Project struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Site   string `json:"site"`
	Client string `json:"client"`
}

// Kind is what an entry records.
type Kind string

const (
	KindFacts      Kind = "facts"
	KindEstimate   Kind = "estimate"
	KindBill       Kind = "bill"
	KindPayment    Kind = "payment"
	KindProof      Kind = "proof"
	KindStoppage   Kind = "stoppage"
	KindCompletion Kind = "completion"
	KindOrder      Kind = "order"
	KindFiled      Kind = "filed"
	KindWorker     Kind = "worker"
	KindWithdraw   Kind = "withdraw"
)

// Routes by which cess reaches the Board.
const (
	RouteAdvance  = "advance"  // the employer pays in advance on a self-assessment, rule 41(2)(a)
	RouteDeducted = "deducted" // a government or PSU client deducts it from bills, rule 41(2)(d)
)

// How a payment was made.
const (
	HowPaid     = "paid"     // deposited by the employer with the Board, cess collector or local authority
	HowDeducted = "deducted" // deducted at source from a bill by the client
	HowInterest = "interest" // interest on late cess, kept apart from the cess itself
)

// Forms that can be marked filed, by their central number.
var Forms = []string{"XV", "XVI", "XVII", "XVIII", "XIX"}

// Facts describe the work. One version is current per project.
type Facts struct {
	Commenced      Date   `json:"commenced"`
	DurationMonths int    `json:"durationMonths"`
	Route          string `json:"route"`
	Nature         string `json:"nature"`
	Area           string `json:"area"`
	OwnResidence   bool   `json:"ownResidence"`
	FactoryOrMine  bool   `json:"factoryOrMine"`
	MaxWorkers     int    `json:"maxWorkers"` // 0 = not entered
}

// Worker is one line of the worker register.
type Worker struct {
	Name       string `json:"name"`
	Trade      string `json:"trade"`
	Aadhaar    string `json:"aadhaar"`
	Born       Date   `json:"born"`
	Address    string `json:"address"`
	DailyWage  int64  `json:"dailyWage"` // paise per day
	DaysWorked int    `json:"daysWorked"`
	DaysAsOn   Date   `json:"daysAsOn"`
	BoardReg   string `json:"boardReg"`
	BoardRegOn Date   `json:"boardRegOn"`
	LeftOn     Date   `json:"leftOn"`
}

// Entry is one line of the append-only log. Which fields are used depends on
// the kind. Amount is the work value of a bill, the amount of a payment, and
// the cess assessed in an order. CessBP and InterestBP are the figures in
// force when the entry was recorded, kept inside it so that changing the
// figures later cannot quietly re-price what was already worked out.
type Entry struct {
	Seq        int       `json:"seq"`
	RecordedAt time.Time `json:"recordedAt"`
	Project    string    `json:"project,omitempty"`
	Kind       Kind      `json:"kind"`
	Supersedes int       `json:"supersedes,omitempty"`
	Target     int       `json:"target,omitempty"`
	On         Date      `json:"on"`
	Ref        string    `json:"ref,omitempty"`
	Amount     int64     `json:"amount,omitempty"`
	Note       string    `json:"note,omitempty"`

	Year         int    `json:"year,omitempty"`
	Cost         int64  `json:"cost,omitempty"`
	Land         int64  `json:"land,omitempty"`
	Compensation int64  `json:"compensation,omitempty"`
	RatesBasis   string `json:"ratesBasis,omitempty"`
	Engineer     string `json:"engineer,omitempty"`
	DueOn        Date   `json:"dueOn"`
	Excluded     int64  `json:"excluded,omitempty"`
	How          string `json:"how,omitempty"`
	Form         string `json:"form,omitempty"`

	Facts  *Facts  `json:"facts,omitempty"`
	Worker *Worker `json:"worker,omitempty"`

	CessBP     int `json:"cessBP,omitempty"`
	InterestBP int `json:"interestBP,omitempty"`
}

// New is an empty register with the central figures, unconfirmed.
func New() *Register {
	return &Register{Figures: DefaultFigures(), Projects: []Project{}, Entries: []Entry{}}
}

// Normalise puts empty lists back after loading.
func (r *Register) Normalise() {
	if r.Projects == nil {
		r.Projects = []Project{}
	}
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
}

// Check is run on a file that was just read: an entry list that does not hang
// together is refused rather than shown with numbers that are wrong.
func (r *Register) Check() error {
	ids := map[string]bool{}
	for _, p := range r.Projects {
		if p.ID == "" || ids[p.ID] {
			return fmt.Errorf("project %q is missing an id or is listed twice", p.Name)
		}
		ids[p.ID] = true
	}
	for i, e := range r.Entries {
		if e.Seq != i+1 {
			return fmt.Errorf("entry %d is numbered %d: entries are out of order or one is missing", i+1, e.Seq)
		}
		if e.Kind != KindWorker && !(e.Kind == KindWithdraw && e.Project == "") && !ids[e.Project] {
			return fmt.Errorf("entry #%d belongs to no known project", e.Seq)
		}
		if e.Supersedes < 0 || e.Target < 0 || (e.Supersedes != 0 && (e.Supersedes >= e.Seq || r.Entries[e.Supersedes-1].Kind != e.Kind)) || e.Target >= e.Seq {
			return fmt.Errorf("entry #%d points at an entry that is not before it, or of another kind", e.Seq)
		}
		if (e.Kind == KindFacts && e.Facts == nil) || (e.Kind == KindWorker && e.Worker == nil) {
			return fmt.Errorf("entry #%d has lost its details", e.Seq)
		}
		for _, a := range []int64{e.Amount, e.Cost, e.Land, e.Compensation, e.Excluded} {
			if a < 0 || a > MaxAmount {
				return fmt.Errorf("entry #%d holds an amount out of range", e.Seq)
			}
		}
	}
	return r.Figures.Validate()
}

// Project finds a project by id.
func (r *Register) Project(id string) (Project, bool) {
	for _, p := range r.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

// AddProject adds a project label.
func (r *Register) AddProject(p Project) (Project, error) {
	p.Name, p.Site, p.Client = strings.TrimSpace(p.Name), strings.TrimSpace(p.Site), strings.TrimSpace(p.Client)
	if p.Name == "" {
		return Project{}, errors.New("give the project a name")
	}
	if len(p.Name) > maxText || len(p.Site) > maxText || len(p.Client) > maxText {
		return Project{}, errors.New("a name, site or client is too long")
	}
	for _, o := range r.Projects {
		if Fold(o.Name) == Fold(p.Name) {
			return Project{}, fmt.Errorf("there is already a project %q", o.Name)
		}
	}
	p.ID = fmt.Sprintf("p%d", len(r.Projects)+1)
	r.Projects = append(r.Projects, p)
	return p, nil
}

// RenameProject changes the label only; nothing worked out depends on it.
func (r *Register) RenameProject(p Project) (Project, error) {
	for i := range r.Projects {
		if r.Projects[i].ID != p.ID {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" || len(name) > maxText || len(p.Site) > maxText || len(p.Client) > maxText {
			return Project{}, errors.New("give a name, and keep each field under 300 characters")
		}
		for _, o := range r.Projects {
			if o.ID != p.ID && Fold(o.Name) == Fold(name) {
				return Project{}, fmt.Errorf("there is already a project %q", o.Name)
			}
		}
		r.Projects[i] = Project{ID: p.ID, Name: name, Site: strings.TrimSpace(p.Site), Client: strings.TrimSpace(p.Client)}
		return r.Projects[i], nil
	}
	return Project{}, fmt.Errorf("there is no project %q", p.ID)
}

// Fold reduces a name or reference to what a person means by it: case,
// spaces and punctuation removed, so "RA-4" and "ra 4" are the same bill and
// "A. Rao" matches "a rao".
func Fold(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// Root is the seq of the first version of an entry. A payment that names a
// bill, or a proof that names a payment, names it by root, so a correction of
// the bill does not orphan the payment.
func (r *Register) Root(seq int) int {
	for seq > 0 && seq <= len(r.Entries) && r.Entries[seq-1].Supersedes != 0 {
		seq = r.Entries[seq-1].Supersedes
	}
	return seq
}

// Effective is the counted entries of one project ("" for the worker
// register), in recording order: the latest version of each, and none that
// was withdrawn.
func (r *Register) Effective(project string) []Entry {
	replaced := map[int]bool{}
	for _, e := range r.Entries {
		if e.Supersedes != 0 {
			replaced[e.Supersedes] = true
		}
		if e.Kind == KindWithdraw {
			replaced[e.Target] = true
		}
	}
	out := []Entry{}
	for _, e := range r.Entries {
		if e.Project != project || replaced[e.Seq] || e.Kind == KindWithdraw {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Status of an entry in the full log.
type LogLine struct {
	Entry
	Counted      bool   `json:"counted"`
	ReplacedBy   int    `json:"replacedBy,omitempty"`
	WithdrawnBy  int    `json:"withdrawnBy,omitempty"`
	RootSeq      int    `json:"root"`
	StaleFigures string `json:"staleFigures,omitempty"`
}

// Log is every entry of a project, counted or not, newest first.
func (r *Register) Log(project string) []LogLine {
	by := map[int]int{}
	gone := map[int]int{}
	for _, e := range r.Entries {
		if e.Supersedes != 0 {
			by[e.Supersedes] = e.Seq
		}
		if e.Kind == KindWithdraw {
			gone[e.Target] = e.Seq
		}
	}
	out := []LogLine{}
	for i := len(r.Entries) - 1; i >= 0; i-- {
		e := r.Entries[i]
		if e.Project != project {
			continue
		}
		l := LogLine{Entry: e, Counted: by[e.Seq] == 0 && gone[e.Seq] == 0 && e.Kind != KindWithdraw,
			ReplacedBy: by[e.Seq], WithdrawnBy: gone[e.Seq], RootSeq: r.Root(e.Seq)}
		if l.Counted {
			l.StaleFigures = r.staleText(e)
		}
		out = append(out, l)
	}
	return out
}

// staleText says how an entry's own figures differ from the current ones.
func (r *Register) staleText(e Entry) string {
	var parts []string
	if (e.Kind == KindEstimate || e.Kind == KindBill) && e.CessBP != r.Figures.CessBP {
		parts = append(parts, fmt.Sprintf("worked at a cess rate of %s, the figures now say %s", FormatPercent(e.CessBP), FormatPercent(r.Figures.CessBP)))
	}
	if (e.Kind == KindEstimate || e.Kind == KindOrder) && e.InterestBP != r.Figures.InterestBP {
		parts = append(parts, fmt.Sprintf("interest at %s a month, the figures now say %s", FormatPercent(e.InterestBP), FormatPercent(r.Figures.InterestBP)))
	}
	return strings.Join(parts, "; ")
}

// Stale lists every counted entry still worked at figures other than the
// current ones, so a corrected rate never leaves old entries quietly counted
// at the old one.
type StaleEntry struct {
	Seq       int    `json:"seq"`
	ProjectID string `json:"projectId"`
	Project   string `json:"project"`
	Kind      Kind   `json:"kind"`
	Ref       string `json:"ref"`
	Why       string `json:"why"`
}

func (r *Register) Stale() []StaleEntry {
	out := []StaleEntry{}
	for _, p := range r.Projects {
		for _, e := range r.Effective(p.ID) {
			if why := r.staleText(e); why != "" {
				ref := e.Ref
				if e.Kind == KindEstimate {
					ref = yearLabel(e.Year)
				}
				out = append(out, StaleEntry{Seq: e.Seq, ProjectID: p.ID, Project: p.Name, Kind: e.Kind, Ref: ref, Why: why})
			}
		}
	}
	return out
}

func yearLabel(y int) string {
	if y == 0 {
		return "whole project"
	}
	return fmt.Sprintf("year %d", y)
}

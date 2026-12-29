package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cessclear-bocw-labour-cess-worker/internal/cess"
)

// maxBodyBytes caps every request body; nothing the interface sends is large.
const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store. Every
// amount arrives as the text the person typed and is parsed here, by the one
// tested parser, never in the page.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// Only a loopback name may reach the register, so a page on another site
	// that rebinds its own domain to 127.0.0.1 cannot read Aadhaar numbers.
	host := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		host = h
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" && host != "[::1]" {
		writeError(w, http.StatusForbidden, errors.New("this tool answers only on its loopback address"))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON"))
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			writeError(w, http.StatusForbidden, errors.New("a write from another origin was refused"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/project", s.handleProject)
	s.mux.HandleFunc("GET /api/alerts", s.handleAlerts)
	s.mux.HandleFunc("GET /api/workers", s.handleWorkers)
	s.mux.HandleFunc("GET /api/worksheet", s.handleWorksheet)
	s.mux.HandleFunc("GET /api/backup.json", s.handleBackup)
	s.mux.HandleFunc("POST /api/project", s.handleAddProject)
	s.mux.HandleFunc("PUT /api/project", s.handleRenameProject)
	s.mux.HandleFunc("POST /api/entry", s.handleAddEntry)
	s.mux.HandleFunc("PUT /api/figures", s.handleFigures)
	s.mux.HandleFunc("PUT /api/employer", s.handleEmployer)
}

func (s *Server) today() cess.Date {
	n := s.now()
	return cess.NewDate(n.Year(), n.Month(), n.Day())
}

// asOf is the date a view is worked out for: today unless a later one is
// asked for. "Today" is taken on every request, so a page left open
// overnight does not keep working from yesterday.
func (s *Server) asOf(r *http.Request) (cess.Date, error) {
	d, err := cess.ParseDate(r.URL.Query().Get("asOf"))
	if err != nil {
		return d, err
	}
	today := s.today()
	if d.Zero() {
		return today, nil
	}
	// Entries are not filtered by their dates, so a past "as of" would count
	// payments made later and understate what was overdue then.
	if d.Before(today) {
		return d, fmt.Errorf("as of %s is before today (%s): only today or a later date can be shown, because payments recorded since would still be counted", d, today)
	}
	return d, nil
}

// ---------- reads ----------

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{
		"today":    s.today(),
		"dataFile": s.store.Path(),
		"sources":  cess.Sources(),
		"states":   cess.States(),
		"defaults": cess.DefaultFigures(),
		"forms":    cess.Forms,
	}
	s.store.Read(func(reg *cess.Register) {
		out["employer"] = reg.Employer
		out["figures"] = reg.Figures
		out["projects"] = append([]cess.Project{}, reg.Projects...)
		out["stale"] = reg.Stale()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProject(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := r.URL.Query().Get("id")
	var out map[string]any
	s.store.Read(func(reg *cess.Register) {
		var pos cess.Position
		if pos, err = reg.Position(id, asOf); err != nil {
			return
		}
		out = map[string]any{"position": pos, "log": reg.Log(id)}
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out []cess.Deadline
	var confirmed bool
	s.store.Read(func(reg *cess.Register) { out, confirmed = reg.Alerts(asOf), reg.Figures.Confirmed })
	writeJSON(w, http.StatusOK, map[string]any{"asOf": asOf, "alerts": out, "confirmed": confirmed})
}

func (s *Server) handleWorkers(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out map[string]any
	s.store.Read(func(reg *cess.Register) {
		lines := reg.Workers(asOf)
		// The log is shown with the Aadhaar masked: the full number goes only onto the registration sheet.
		log := reg.Log("")
		for i := range log {
			if log[i].Worker != nil {
				wk := *log[i].Worker
				wk.Aadhaar = cess.MaskAadhaar(wk.Aadhaar)
				log[i].Worker = &wk
			}
		}
		out = map[string]any{"asOf": asOf, "workers": lines, "log": log}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleWorksheet(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	q := r.URL.Query()
	var ws cess.Worksheet
	s.store.Read(func(reg *cess.Register) {
		if raw := q.Get("worker"); raw != "" {
			root, convErr := strconv.Atoi(raw)
			if convErr != nil {
				err = fmt.Errorf("%q is not a worker number", raw)
				return
			}
			ws, err = reg.WorkerWorksheet(root, asOf)
			return
		}
		ws, err = reg.ProjectWorksheet(q.Get("project"), q.Get("form"), asOf)
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"worksheet": ws, "asOf": asOf, "generatedAt": s.now().UTC().Format(time.RFC3339)})
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	var err error
	s.store.Read(func(reg *cess.Register) { raw, err = json.MarshalIndent(reg, "", "  ") })
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// The file name carries the date only: no project, employer or worker name.
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="cessclear-backup-%s.json"`, s.today()))
	_, _ = w.Write(append(raw, '\n'))
}

// ---------- writes ----------

func (s *Server) handleAddProject(w http.ResponseWriter, r *http.Request) {
	var in cess.Project
	if !readJSON(w, r, &in) {
		return
	}
	var saved cess.Project
	err := s.store.Write(func(reg *cess.Register) error {
		var err error
		saved, err = reg.AddProject(in)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleRenameProject(w http.ResponseWriter, r *http.Request) {
	var in cess.Project
	if !readJSON(w, r, &in) {
		return
	}
	var saved cess.Project
	err := s.store.Write(func(reg *cess.Register) error {
		var err error
		saved, err = reg.RenameProject(in)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type entryIn struct {
	Kind         string `json:"kind"`
	Project      string `json:"project"`
	Supersedes   int    `json:"supersedes"`
	Target       int    `json:"target"`
	On           string `json:"on"`
	Ref          string `json:"ref"`
	Amount       string `json:"amount"`
	Note         string `json:"note"`
	Year         string `json:"year"`
	Cost         string `json:"cost"`
	Land         string `json:"land"`
	Compensation string `json:"compensation"`
	RatesBasis   string `json:"ratesBasis"`
	Engineer     string `json:"engineer"`
	DueOn        string `json:"dueOn"`
	Excluded     string `json:"excluded"`
	How          string `json:"how"`
	Form         string `json:"form"`
	Facts        *struct {
		Commenced      string `json:"commenced"`
		DurationMonths string `json:"durationMonths"`
		Route          string `json:"route"`
		Nature         string `json:"nature"`
		Area           string `json:"area"`
		OwnResidence   bool   `json:"ownResidence"`
		FactoryOrMine  bool   `json:"factoryOrMine"`
		MaxWorkers     string `json:"maxWorkers"`
	} `json:"facts"`
	Worker *struct {
		Name       string `json:"name"`
		Trade      string `json:"trade"`
		Aadhaar    string `json:"aadhaar"`
		Born       string `json:"born"`
		Address    string `json:"address"`
		DailyWage  string `json:"dailyWage"`
		DaysWorked string `json:"daysWorked"`
		DaysAsOn   string `json:"daysAsOn"`
		BoardReg   string `json:"boardReg"`
		BoardRegOn string `json:"boardRegOn"`
		LeftOn     string `json:"leftOn"`
	} `json:"worker"`
}

// amount reads an optional typed amount; empty is zero.
func amount(raw, what string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	v, err := cess.ParseAmount(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	return v, nil
}

// wholeNumber reads an optional whole number; empty is zero.
func wholeNumber(raw, what string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a whole number", what, raw)
	}
	return n, nil
}

func (in entryIn) parse() (cess.Entry, error) {
	out := cess.Entry{Kind: cess.Kind(in.Kind), Project: in.Project, Supersedes: in.Supersedes, Target: in.Target,
		Ref: in.Ref, Note: in.Note, RatesBasis: in.RatesBasis, Engineer: in.Engineer, How: in.How, Form: in.Form}
	var err error
	// An empty box would read as an order for ₹0 and wipe out every due; a nil order must be typed as 0.
	if out.Kind == cess.KindOrder && strings.TrimSpace(in.Amount) == "" {
		return out, errors.New("give the total cess assessed in the order (type 0 only if the order assesses no cess)")
	}
	if out.On, err = cess.ParseDate(in.On); err != nil {
		return out, err
	}
	if out.DueOn, err = cess.ParseDate(in.DueOn); err != nil {
		return out, fmt.Errorf("due date: %w", err)
	}
	for _, f := range []struct {
		raw, what string
		into      *int64
	}{{in.Amount, "amount", &out.Amount}, {in.Cost, "total estimated cost", &out.Cost}, {in.Land, "cost of land", &out.Land},
		{in.Compensation, "compensation", &out.Compensation}, {in.Excluded, "amount left out", &out.Excluded}} {
		if *f.into, err = amount(f.raw, f.what); err != nil {
			return out, err
		}
	}
	if out.Year, err = wholeNumber(in.Year, "year"); err != nil {
		return out, err
	}
	if in.Facts != nil {
		f := cess.Facts{Route: in.Facts.Route, Nature: in.Facts.Nature, Area: in.Facts.Area, OwnResidence: in.Facts.OwnResidence, FactoryOrMine: in.Facts.FactoryOrMine}
		if f.Commenced, err = cess.ParseDate(in.Facts.Commenced); err != nil {
			return out, fmt.Errorf("commencement: %w", err)
		}
		if f.DurationMonths, err = wholeNumber(in.Facts.DurationMonths, "duration"); err != nil {
			return out, err
		}
		if f.MaxWorkers, err = wholeNumber(in.Facts.MaxWorkers, "workers"); err != nil {
			return out, err
		}
		out.Facts = &f
	}
	if in.Worker != nil {
		x := in.Worker
		wk := cess.Worker{Name: x.Name, Trade: x.Trade, Aadhaar: x.Aadhaar, Address: x.Address, BoardReg: x.BoardReg}
		for _, d := range []struct {
			raw, what string
			into      *cess.Date
		}{{x.Born, "date of birth", &wk.Born}, {x.DaysAsOn, "days worked out on", &wk.DaysAsOn}, {x.BoardRegOn, "Board registration date", &wk.BoardRegOn}, {x.LeftOn, "date left", &wk.LeftOn}} {
			if *d.into, err = cess.ParseDate(d.raw); err != nil {
				return out, fmt.Errorf("%s: %w", d.what, err)
			}
		}
		if wk.DailyWage, err = amount(x.DailyWage, "daily wage"); err != nil {
			return out, err
		}
		if wk.DaysWorked, err = wholeNumber(x.DaysWorked, "days of building work"); err != nil {
			return out, err
		}
		out.Worker = &wk
	}
	return out, nil
}

func (s *Server) handleAddEntry(w http.ResponseWriter, r *http.Request) {
	var in entryIn
	if !readJSON(w, r, &in) {
		return
	}
	entry, err := in.parse()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved cess.Entry
	err = s.store.Write(func(reg *cess.Register) error {
		var err error
		saved, err = reg.Append(entry, s.today(), s.now())
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if saved.Worker != nil {
		wk := *saved.Worker
		wk.Aadhaar = cess.MaskAadhaar(wk.Aadhaar)
		saved.Worker = &wk
	}
	writeJSON(w, http.StatusOK, saved)
}

type figuresIn struct {
	State         string `json:"state"`
	Cess          string `json:"cess"`
	Interest      string `json:"interest"`
	XVDays        string `json:"xvDays"`
	XVIIDays      string `json:"xviiDays"`
	XVIIIDays     string `json:"xviiiDays"`
	FinalPayDays  string `json:"finalPayDays"`
	DepositDays   string `json:"depositDays"`
	AppealDays    string `json:"appealDays"`
	ScrutinyAbove string `json:"scrutinyAbove"`
	OwnHomeLimit  string `json:"ownHomeLimit"`
	MinWorkers    string `json:"minWorkers"`
	FormXV        string `json:"formXV"`
	FormXVI       string `json:"formXVI"`
	FormXVII      string `json:"formXVII"`
	FormXVIII     string `json:"formXVIII"`
	FormXIX       string `json:"formXIX"`
	AlertDays     string `json:"alertDays"`
	Confirm       bool   `json:"confirm"`
	ConfirmedBy   string `json:"confirmedBy"`
}

func (in figuresIn) parse() (cess.Figures, error) {
	f := cess.Figures{State: strings.TrimSpace(in.State), FormXV: strings.TrimSpace(in.FormXV), FormXVI: strings.TrimSpace(in.FormXVI),
		FormXVII: strings.TrimSpace(in.FormXVII), FormXVIII: strings.TrimSpace(in.FormXVIII), FormXIX: strings.TrimSpace(in.FormXIX),
		Confirmed: in.Confirm, ConfirmedBy: strings.TrimSpace(in.ConfirmedBy)}
	var err error
	if f.CessBP, err = cess.ParsePercent(in.Cess); err != nil {
		return f, fmt.Errorf("cess rate: %w", err)
	}
	if f.InterestBP, err = cess.ParsePercent(in.Interest); err != nil {
		return f, fmt.Errorf("interest rate: %w", err)
	}
	for _, d := range []struct {
		raw, what string
		into      *int
	}{{in.XVDays, "Form XV period", &f.XVDays}, {in.XVIIDays, "Form XVII period", &f.XVIIDays}, {in.XVIIIDays, "Form XVIII period", &f.XVIIIDays},
		{in.FinalPayDays, "final cess period", &f.FinalPayDays}, {in.DepositDays, "client deposit period", &f.DepositDays},
		{in.AppealDays, "appeal period", &f.AppealDays}, {in.MinWorkers, "worker line", &f.MinWorkers}, {in.AlertDays, "look-ahead", &f.AlertDays}} {
		if *d.into, err = wholeNumber(d.raw, d.what); err != nil {
			return f, err
		}
	}
	if f.ScrutinyAbove, err = cess.ParseAmount(in.ScrutinyAbove); err != nil {
		return f, fmt.Errorf("scrutiny line: %w", err)
	}
	if f.OwnHomeLimit, err = cess.ParseAmount(in.OwnHomeLimit); err != nil {
		return f, fmt.Errorf("own-residence line: %w", err)
	}
	return f, f.Validate()
}

func (s *Server) handleFigures(w http.ResponseWriter, r *http.Request) {
	var in figuresIn
	if !readJSON(w, r, &in) {
		return
	}
	f, err := in.parse()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if f.Confirmed {
		f.ConfirmedOn = s.today()
	} else {
		f.ConfirmedBy = ""
	}
	var stale []cess.StaleEntry
	err = s.store.Write(func(reg *cess.Register) error {
		reg.Figures = f
		stale = reg.Stale()
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"figures": f, "stale": stale})
}

func (s *Server) handleEmployer(w http.ResponseWriter, r *http.Request) {
	var in cess.Employer
	if !readJSON(w, r, &in) {
		return
	}
	for _, v := range []*string{&in.Establishment, &in.Address, &in.Name, &in.Authorised, &in.Mobile, &in.Email} {
		*v = strings.TrimSpace(*v)
		if len(*v) > 600 {
			writeError(w, http.StatusBadRequest, errors.New("a field is too long"))
			return
		}
	}
	err := s.store.Write(func(reg *cess.Register) error { reg.Employer = in; return nil })
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// ---------- helpers ----------

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the request could not be read: %w", err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

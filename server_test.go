package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/cessclear-bocw-labour-cess-worker/internal/cess"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>")}})
	s.now = func() time.Time { return time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local) }
	return s, path
}

func call(t *testing.T, s *Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:20722"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func ok(t *testing.T, s *Server, method, path, body string) map[string]any {
	t.Helper()
	code, out := call(t, s, method, path, body)
	if code != 200 {
		t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

const figuresBody = `{"state":"Karnataka","cess":"1","interest":"1","xvDays":"60","xviiDays":"60","xviiiDays":"60","finalPayDays":"60","depositDays":"30","appealDays":"90","scrutinyAbove":"10,00,000","ownHomeLimit":"50,00,000","minWorkers":"10","formXV":"Form XV","formXVI":"Form XVI","formXVII":"Form XVII","formXVIII":"Form XVIII","formXIX":"Form XIX","alertDays":"30","confirm":true,"confirmedBy":"S. Kumar"}`

func TestEndToEndThroughTheAPI(t *testing.T) {
	s, path := newTestServer(t)
	id := ok(t, s, "POST", "/api/project", `{"name":"Block A","site":"Hebbal"}`)["id"].(string)
	ok(t, s, "POST", "/api/entry", `{"kind":"facts","project":"`+id+`","facts":{"commenced":"2026-10-01","route":"advance","durationMonths":"8","maxWorkers":"35"}}`)

	// Until the figures are confirmed, nothing that prices cess can be recorded.
	code, out := call(t, s, "POST", "/api/entry", `{"kind":"estimate","project":"`+id+`","cost":"1,00,00,000","dueOn":"2026-10-01"}`)
	if code != 400 || !strings.Contains(out["error"].(string), "confirm the figures") {
		t.Fatalf("%d %v", code, out)
	}
	ok(t, s, "PUT", "/api/figures", figuresBody)

	// A decimal comma is refused with what was typed, not read as 15 lakh.
	code, out = call(t, s, "POST", "/api/entry", `{"kind":"estimate","project":"`+id+`","cost":"1,5","dueOn":"2026-10-01"}`)
	if code != 400 || !strings.Contains(out["error"].(string), `"1,5"`) {
		t.Fatalf("%d %v", code, out)
	}
	ok(t, s, "POST", "/api/entry", `{"kind":"estimate","project":"`+id+`","year":"0","cost":"1,00,00,000","land":"20,00,000","compensation":"0","dueOn":"2026-10-01","engineer":"R. Iyer, CE 123"}`)
	ok(t, s, "POST", "/api/entry", `{"kind":"payment","project":"`+id+`","how":"paid","on":"2026-10-20","amount":"50,000","ref":"CH-1"}`)

	pos := ok(t, s, "GET", "/api/project?id="+id, "")["position"].(map[string]any)
	// 1% of (1,00,00,000 − 20,00,000) = 80,000; paid 50,000 on 20 Oct, 19 days late = 1 month → 500;
	// 30,000 open from 1 Oct to 29 Dec = 3 months → 900.
	if pos["assessed"].(float64) != 8000000 || pos["balance"].(float64) != 3000000 || pos["interest"].(float64) != 140000 {
		t.Fatalf("assessed %v balance %v interest %v", pos["assessed"], pos["balance"], pos["interest"])
	}

	ws := ok(t, s, "GET", "/api/worksheet?project="+id+"&form=payment", "")["worksheet"].(map[string]any)
	if len(ws["draft"].([]any)) != 0 {
		t.Fatalf("confirmed figures still draft: %v", ws["draft"])
	}
	// Changing a figure without confirming again makes every sheet a draft.
	ok(t, s, "PUT", "/api/figures", strings.Replace(strings.Replace(figuresBody, `"confirm":true`, `"confirm":false`, 1), `"xvDays":"60"`, `"xvDays":"45"`, 1))
	ws = ok(t, s, "GET", "/api/worksheet?project="+id+"&form=payment", "")["worksheet"].(map[string]any)
	if len(ws["draft"].([]any)) == 0 {
		t.Fatal("unconfirmed figures did not stamp the sheet draft")
	}

	// It survives a restart.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(r *cess.Register) {
		if len(r.Entries) != 3 || r.Figures.XVDays != 45 || r.Figures.Confirmed {
			t.Fatalf("reopened: %d entries, %+v", len(r.Entries), r.Figures)
		}
	})
}

func TestAadhaarStaysMasked(t *testing.T) {
	s, path := newTestServer(t)
	base := "23412341234"
	full := base + string(rune('0'+cess.VerhoeffDigit(base)))
	body := `{"kind":"worker","worker":{"name":"Asha Rao","trade":"Mason","aadhaar":"` + full + `","born":"1990-05-01","dailyWage":"750","daysWorked":"120","daysAsOn":"2026-12-28"}}`
	code, out := call(t, s, "POST", "/api/entry", body)
	if code != 200 || strings.Contains(mustJSON(out), full) {
		t.Fatalf("%d: the reply to a new worker carries the full number: %v", code, out)
	}
	workers := ok(t, s, "GET", "/api/workers", "")
	if strings.Contains(mustJSON(workers), full[:8]) {
		t.Fatal("the worker list carries the full Aadhaar number")
	}
	root := int(workers["workers"].([]any)[0].(map[string]any)["root"].(float64))
	sheet := ok(t, s, "GET", "/api/worksheet?worker="+strconv.Itoa(root), "")
	if !strings.Contains(mustJSON(sheet), full[:4]+" "+full[4:8]) {
		t.Fatal("the registration sheet lacks the full number")
	}
	req := httptest.NewRequest("GET", "http://127.0.0.1:20722/api/backup.json", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "cessclear-backup-2026-12-29.json") || strings.Contains(cd, "Asha") {
		t.Fatalf("backup file name %q", cd)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}
	// A duplicate Aadhaar typed with spaces is still a duplicate.
	spaced := full[:4] + " " + full[4:8] + " " + full[8:]
	code, _ = call(t, s, "POST", "/api/entry", strings.Replace(strings.Replace(body, full, spaced, 1), "Asha Rao", "Other", 1))
	if code != 400 {
		t.Fatal("a duplicate Aadhaar with spaces was accepted")
	}
}

func TestBoundaries(t *testing.T) {
	s, _ := newTestServer(t)
	if code, _ := call(t, s, "GET", "/api/alerts?asOf=2026-12-01", ""); code != 400 {
		t.Fatal("a past as-of date was accepted")
	}
	req := httptest.NewRequest("GET", "http://evil.example/api/state", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("a foreign Host got %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:20722/api/project", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("a cross-origin write got %d", rec.Code)
	}
	if code, _ := call(t, s, "PUT", "/api/figures", strings.Replace(figuresBody, `"cess":"1"`, `"cess":"3"`, 1)); code != 400 {
		t.Fatal("a 3% cess was accepted")
	}
	if code, _ := call(t, s, "PUT", "/api/figures", strings.Replace(figuresBody, `"state":"Karnataka"`, `"state":""`, 1)); code != 400 {
		t.Fatal("figures were confirmed with no State")
	}
	if code, _ := call(t, s, "POST", "/api/entry", `{"kind":"bill","project":"p1","sneaky":1}`); code != 400 {
		t.Fatal("an unknown field was accepted")
	}
}

// Trap 23: a damaged file never opens as an empty register, and a failed
// save leaves memory as it was.
func TestDamagedDataFilesAreRefused(t *testing.T) {
	for name, content := range map[string]string{
		"empty":       "",
		"cut off":     `{"figures":{},"projects":[],"entries":[{"seq":1,`,
		"not json":    "hello",
		"null":        "null",
		"no lists":    "{}",
		"resequenced": `{"figures":` + figuresJSON() + `,"projects":[{"id":"p1","name":"A"}],"entries":[{"seq":2,"project":"p1","kind":"bill","on":"2026-12-01","dueOn":""}]}`,
		// Review: these opened (or crashed at start-up) instead of being refused.
		"negative supersedes": `{"figures":` + figuresJSON() + `,"projects":[{"id":"p1","name":"A"}],"entries":[{"seq":1,"project":"p1","kind":"bill","on":"2026-12-01","dueOn":"","amount":100},{"seq":2,"project":"p1","kind":"bill","supersedes":-1,"on":"2026-12-01","dueOn":"","amount":100}]}`,
		"facts missing":       `{"figures":` + figuresJSON() + `,"projects":[{"id":"p1","name":"A"}],"entries":[{"seq":1,"project":"p1","kind":"facts","on":"2026-12-01","dueOn":""}]}`,
		"worker missing":      `{"figures":` + figuresJSON() + `,"projects":[],"entries":[{"seq":1,"kind":"worker","on":"2026-12-01","dueOn":""}]}`,
		"negative amount":     `{"figures":` + figuresJSON() + `,"projects":[{"id":"p1","name":"A"}],"entries":[{"seq":1,"project":"p1","kind":"payment","how":"paid","on":"2026-12-01","dueOn":"","amount":-500000}]}`,
	} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened", name)
		}
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	s, _ := newTestServer(t)
	err := s.store.Write(func(r *cess.Register) error {
		r.Employer.Name = "changed"
		return errors.New("refused")
	})
	if err == nil {
		t.Fatal("no error")
	}
	s.store.Read(func(r *cess.Register) {
		if r.Employer.Name != "" {
			t.Fatal("memory changed after a failed write")
		}
	})
}

func figuresJSON() string {
	raw, _ := json.Marshal(cess.DefaultFigures())
	return string(raw)
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// Review: an order typed with its amount left empty read as an order for ₹0,
// which wiped every due and its interest and called the payments "paid in excess".
func TestOrderWithEmptyAmountIsRefused(t *testing.T) {
	s, _ := newTestServer(t)
	ok(t, s, "PUT", "/api/figures", figuresBody)
	id := ok(t, s, "POST", "/api/project", `{"name":"Villa C"}`)["id"].(string)
	ok(t, s, "POST", "/api/entry", `{"kind":"facts","project":"`+id+`","facts":{"commenced":"2026-06-01","route":"advance"}}`)
	ok(t, s, "POST", "/api/entry", `{"kind":"estimate","project":"`+id+`","cost":"2,00,00,000","dueOn":"2026-06-30","engineer":"CE"}`)
	ok(t, s, "POST", "/api/entry", `{"kind":"payment","project":"`+id+`","how":"paid","on":"2026-06-30","amount":"1,50,000","ref":"C1"}`)
	for _, amt := range []string{"", "  "} {
		code, out := call(t, s, "POST", "/api/entry", `{"kind":"order","project":"`+id+`","ref":"ORD/1","on":"2026-12-20","dueOn":"2027-01-15","amount":"`+amt+`"}`)
		if code != 400 || !strings.Contains(out["error"].(string), "total cess assessed") {
			t.Fatalf("amount %q: %d %v", amt, code, out)
		}
	}
	pos := ok(t, s, "GET", "/api/project?id="+id, "")["position"].(map[string]any)
	// 1% of 2 crore = 2,00,000; 50,000 open from 30 Jun to 29 Dec = 6 months at 1% = 3,000.
	if pos["liability"].(float64) != 20000000 || pos["balance"].(float64) != 5000000 || pos["interest"].(float64) != 300000 {
		t.Fatalf("liability %v balance %v interest %v", pos["liability"], pos["balance"], pos["interest"])
	}
	// A nil order typed as 0 is still possible.
	ok(t, s, "POST", "/api/entry", `{"kind":"order","project":"`+id+`","ref":"ORD/1","on":"2026-12-20","dueOn":"2027-01-15","amount":"0"}`)
}

// Review: the tool adds bills up, so the bill amount must ask for this bill's
// value alone; an RA bill's up-to-date value typed there counts earlier bills again.
func TestBillAmountAsksForThisBillOnly(t *testing.T) {
	raw, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "this bill only, not the up-to-date total") {
		t.Fatal("the bill amount label does not say to enter this bill's value only")
	}
}

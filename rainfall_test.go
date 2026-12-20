package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustParse(t *testing.T, raw string) *RainfallData {
	t.Helper()
	var d RainfallData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return &d
}

func byPeriod(acs []AverageComparison) map[string]AverageComparison {
	m := make(map[string]AverageComparison, len(acs))
	for _, ac := range acs {
		m[ac.Period] = ac
	}
	return m
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// 2020: Jan 30mm, Feb 10mm, Nov 6mm
// 2021: no rain at all (present as an empty year)
// 2022: Jan 12mm, Feb 5mm (and "now" is mid-February 2022)
const testData = `{
  "2020": [
    {"date": "2020-01-05", "rainfall_mm": 20},
    {"date": "2020-01-06", "rainfall_mm": 10},
    {"date": "2020-02-01", "rainfall_mm": 10},
    {"date": "2020-11-01", "rainfall_mm": 6}
  ],
  "2021": [],
  "2022": [
    {"date": "2022-01-10", "rainfall_mm": 12},
    {"date": "2022-02-03", "rainfall_mm": 5}
  ]
}`

var testNow = time.Date(2022, time.February, 15, 12, 0, 0, 0, time.UTC)

func TestUnmarshalKeepsEmptyYears(t *testing.T) {
	d := mustParse(t, testData)
	want := []int{2020, 2021, 2022}
	if len(d.Years) != len(want) {
		t.Fatalf("Years = %v, want %v", d.Years, want)
	}
	for i := range want {
		if d.Years[i] != want[i] {
			t.Fatalf("Years = %v, want %v", d.Years, want)
		}
	}
	if len(d.Records) != 6 {
		t.Fatalf("got %d records, want 6", len(d.Records))
	}
}

func TestMonthlyAverages(t *testing.T) {
	got := byPeriod(periodAverages(mustParse(t, testData), testNow, monthBucket))
	if len(got) != 12 {
		t.Fatalf("got %d months, want 12", len(got))
	}
	cases := []struct {
		period         string
		avg, lastTotal float64
	}{
		// Jan 2022 is complete, and dry 2021 counts as 0: (30+0+12)/3
		{"01", 14, 12},
		// Feb 2022 is in progress so excluded from the average: (10+0)/2
		{"02", 5, 5},
		// Nov: (6+0)/2; most recent November is 2021 (dry)
		{"11", 3, 0},
		// Never rained in March
		{"03", 0, 0},
	}
	for _, c := range cases {
		ac := got[c.period]
		if !approx(ac.Average, c.avg) || !approx(ac.LastTotal, c.lastTotal) {
			t.Errorf("%s: got avg=%v last=%v, want avg=%v last=%v",
				c.period, ac.Average, ac.LastTotal, c.avg, c.lastTotal)
		}
	}
}

func TestQuarterlyAverages(t *testing.T) {
	got := byPeriod(periodAverages(mustParse(t, testData), testNow, quarterBucket))
	if len(got) != 4 {
		t.Fatalf("got %d quarters, want 4", len(got))
	}
	// Q1 2022 is in progress: average over 2020 and 2021 = (40+0)/2
	if ac := got["Q1"]; !approx(ac.Average, 20) || !approx(ac.LastTotal, 17) {
		t.Errorf("Q1: got %+v, want avg=20 last=17", ac)
	}
	// Q4: (6+0)/2; most recent Q4 is 2021
	if ac := got["Q4"]; !approx(ac.Average, 3) || !approx(ac.LastTotal, 0) {
		t.Errorf("Q4: got %+v, want avg=3 last=0", ac)
	}
}

func TestHalfYearAverages(t *testing.T) {
	got := byPeriod(periodAverages(mustParse(t, testData), testNow, halfYearBucket))
	if ac := got["H1"]; !approx(ac.Average, 20) || !approx(ac.LastTotal, 17) {
		t.Errorf("H1: got %+v, want avg=20 last=17", ac)
	}
	if ac := got["H2"]; !approx(ac.Average, 3) || !approx(ac.LastTotal, 0) {
		t.Errorf("H2: got %+v, want avg=3 last=0", ac)
	}
}

func TestPeriodCompleteAtYearEnd(t *testing.T) {
	// In December, Q4 of the current year is still running and must be excluded.
	now := time.Date(2020, time.December, 20, 0, 0, 0, 0, time.UTC)
	d := mustParse(t, `{"2019": [{"date": "2019-10-01", "rainfall_mm": 8}],
	                    "2020": [{"date": "2020-12-01", "rainfall_mm": 2}]}`)
	got := byPeriod(periodAverages(d, now, quarterBucket))
	if ac := got["Q4"]; !approx(ac.Average, 8) || !approx(ac.LastTotal, 2) {
		t.Errorf("Q4: got %+v, want avg=8 last=2", ac)
	}
}

func TestPeriodTotalsIncludesDryPeriods(t *testing.T) {
	// testData: 2020 Q1=40 Q4=6, 2021 empty, 2022 Q1=17; now is Feb 2022.
	got := periodTotals(mustParse(t, testData), testNow, quarterBucket)

	totals := make(map[string]float64, len(got))
	for _, p := range got {
		totals[p.Period] = p.TotalMM
	}
	// 4 quarters in each of 2020 and 2021, plus 2022-Q1 (in progress); no later 2022 quarters
	if len(got) != 9 {
		t.Fatalf("got %d periods %v, want 9", len(got), got)
	}
	want := map[string]float64{"2020-Q1": 40, "2020-Q2": 0, "2020-Q4": 6, "2021-Q3": 0, "2022-Q1": 17}
	for period, total := range want {
		if v, ok := totals[period]; !ok || !approx(v, total) {
			t.Errorf("%s: got %v (present=%v), want %v", period, v, ok, total)
		}
	}
	if _, ok := totals["2022-Q2"]; ok {
		t.Errorf("2022-Q2 hasn't started yet and should be left out")
	}
	// Ascending by total, ties broken by period
	for i := 1; i < len(got); i++ {
		a, b := got[i-1], got[i]
		if a.TotalMM > b.TotalMM || (a.TotalMM == b.TotalMM && a.Period > b.Period) {
			t.Fatalf("not sorted at %d: %v then %v", i, a, b)
		}
	}
}

func TestPeriodTotalsMonthLabels(t *testing.T) {
	got := periodTotals(mustParse(t, testData), testNow, monthBucket)
	// 12 months in each of 2020 and 2021, plus Jan and Feb 2022
	if len(got) != 26 {
		t.Fatalf("got %d months, want 26", len(got))
	}
	last := got[len(got)-1]
	if last.Period != "2020-01" || !approx(last.TotalMM, 30) {
		t.Errorf("wettest month = %+v, want 2020-01 30mm", last)
	}
}

func TestPageTemplatesRender(t *testing.T) {
	pages := map[string]string{
		"html/index.html":        `src="` + assetURL("yearchart.js") + `"`,
		"html/yearcomp.html":     `src="` + assetURL("yearcomp.js") + `"`,
		"html/yearprogress.html": `src="` + assetURL("yearprogresschart.js") + `"`,
		"html/monthly.html":      `src="` + assetURL("averagechart.js") + `"`,
		"html/quarterly.html":    `src="` + assetURL("averagechart.js") + `"`,
		"html/halfyear.html":     `src="` + assetURL("averagechart.js") + `"`,
		"html/monthcomp.html":    `src="` + assetURL("comparisonchart.js") + `" data-period="month"`,
		"html/quartercomp.html":  `src="` + assetURL("comparisonchart.js") + `" data-period="quarter"`,
		"html/halfyearcomp.html": `src="` + assetURL("comparisonchart.js") + `" data-period="halfyear"`,
	}
	for page, script := range pages {
		rec := httptest.NewRecorder()
		renderJSON(rec, page, []LabelledNumber{{Period: "2024", TotalMM: 1.5}})
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d: %s", page, rec.Code, body)
			continue
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s: Cache-Control %q, want no-cache", page, cc)
		}
		for _, want := range []string{
			`<nav>`,
			`<pre id="chart-data" hidden>[{&#34;Period&#34;:&#34;2024&#34;,&#34;TotalMM&#34;:1.5}]</pre>`,
			`<canvas id="chart">`,
			`href="` + assetURL("rainy.css") + `"`,
			`src="` + assetURL("common.js") + `"`,
			script,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: output is missing %q", page, want)
			}
		}
	}
}

func TestAssetURLChangesWithContent(t *testing.T) {
	for _, name := range []string{"rainy.css", "common.js", "yearchart.js"} {
		url := assetURL(name)
		if !strings.HasPrefix(url, "/html/"+name+"?v=") || len(url) != len("/html/"+name+"?v=")+8 {
			t.Errorf("assetURL(%q) = %q, want /html/%s?v=<8 hex digits>", name, url, name)
		}
	}
	if a, b := assetURL("common.js"), assetURL("yearchart.js"); a[strings.Index(a, "?"):] == b[strings.Index(b, "?"):] {
		t.Errorf("different files got the same version: %s, %s", a, b)
	}

	// A file that changes must get a new URL
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "html"), 0o755); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	write := func(content string) {
		if err := os.WriteFile(filepath.Join("html", "x.js"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("one")
	first := assetURL("x.js")
	write("two")
	if second := assetURL("x.js"); second == first {
		t.Errorf("URL did not change when the file changed: %s", first)
	}
	// A missing file still gets a usable, unversioned URL
	if got := assetURL("missing.js"); got != "/html/missing.js" {
		t.Errorf("assetURL(missing) = %q", got)
	}
}
func TestRoutes(t *testing.T) {
	router := newRouter(".")
	cases := []struct {
		path     string
		status   int
		location string // expected redirect target, if any
	}{
		{"/", http.StatusOK, ""},
		{"/monthly/", http.StatusOK, ""},
		{"/halfyearcomp/", http.StatusOK, ""},
		{"/monthly", http.StatusMovedPermanently, "/monthly/"},
		{"/yearprogress", http.StatusMovedPermanently, "/yearprogress/"},
		{"/html/rainy.css", http.StatusOK, ""},
		{"/html/common.js", http.StatusOK, ""},
		{"/rainfall.go", http.StatusNotFound, ""},
		{"/nope/", http.StatusNotFound, ""},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.status {
			t.Errorf("GET %s: status %d, want %d", c.path, rec.Code, c.status)
		}
		if loc := rec.Header().Get("Location"); loc != c.location {
			t.Errorf("GET %s: Location %q, want %q", c.path, loc, c.location)
		}
	}
}

func TestStaticFilesOnlyUnderHTML(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "html"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"html/site.css":   "body{}",
		"htmlsecrets.txt": "not public",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	router := newRouter(dir)
	for path, want := range map[string]int{
		"/html/site.css":   http.StatusOK,
		"/htmlsecrets.txt": http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("GET %s: status %d, want %d", path, rec.Code, want)
		}
		if want == http.StatusOK && rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("GET %s: Cache-Control %q, want no-cache", path, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestNavLabels(t *testing.T) {
	rec := httptest.NewRecorder()
	renderJSON(rec, "html/index.html", []LabelledNumber{})
	// The labels and order the app has always used
	want := `<a href="/">Yearly</a>
            <a href="/yearcomp/">Y v Y</a>
            <a href="/yearprogress/">Year Progress</a>
            <a href="/monthly/">Monthly</a>
            <a href="/monthcomp/">M vs M</a>
            <a href="/quarterly/">Quarterly</a>
            <a href="/quartercomp/">Q vs Q</a>
            <a href="/halfyear/">Half Year</a>
            <a href="/halfyearcomp/">H vs H</a>`
	if !strings.Contains(rec.Body.String(), want) {
		t.Errorf("nav doesn't match the expected links:\n%s", rec.Body.String())
	}
}

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/mux"
)

// RainfallRecord represents a single rainfall measurement
type RainfallRecord struct {
	Date       time.Time `json:"date"`
	RainfallMM float64   `json:"rainfall_mm"`
}

// RainfallData represents the complete dataset
type RainfallData struct {
	Records []RainfallRecord `json:"records"`
	// Years lists every year in the dataset, including years with no rain
	// records, in ascending order.
	Years []int `json:"-"`
}

type LabelledNumber struct {
	Period  string
	TotalMM float64
}

// AverageComparison represents a comparison of average rainfall over a period with a specific average value
// This can be used to compare the average rainfall for a specific month or year against a known average
type AverageComparison struct {
	Period    string // e.g., "01", "Q1", "H1"
	Average   float64
	LastTotal float64 // Total for the most recent occurrence of the period (possibly still in progress)
}

var dataFile = "rainfall_data.json"

// layoutTemplate is the page layout shared by every page template in html/.
const layoutTemplate = "html/layout.html"

// Custom unmarshaling to handle the nested JSON structure
func (rd *RainfallData) UnmarshalJSON(data []byte) error {
	// First unmarshal into a map to handle the year-based structure
	var yearData map[string][]struct {
		Date       string  `json:"date"`
		RainfallMM float64 `json:"rainfall_mm"`
	}

	if err := json.Unmarshal(data, &yearData); err != nil {
		return err
	}

	// Convert to our flat structure
	rd.Records = make([]RainfallRecord, 0)
	years := make(map[int]struct{})

	for yearKey, yearRecords := range yearData {
		if year, err := strconv.Atoi(yearKey); err == nil {
			years[year] = struct{}{}
		} else {
			log.Printf("Warning: ignoring non-numeric year key %q", yearKey)
		}
		for _, record := range yearRecords {
			// Parse the date string
			date, err := time.Parse("2006-01-02", record.Date)
			if err != nil {
				log.Printf("Warning: could not parse date %s: %v", record.Date, err)
				continue
			}

			rd.Records = append(rd.Records, RainfallRecord{
				Date:       date,
				RainfallMM: record.RainfallMM,
			})
			years[date.Year()] = struct{}{}
		}
	}

	rd.Years = make([]int, 0, len(years))
	for year := range years {
		rd.Years = append(rd.Years, year)
	}
	sort.Ints(rd.Years)
	return nil
}

func readJSONFile(filename string) (*RainfallData, error) {
	// Read the JSON file
	jsonData, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("error reading JSON file: %w", err)
	}
	// Parse the JSON into our struct
	var rainfallData RainfallData
	if err := json.Unmarshal(jsonData, &rainfallData); err != nil {
		return nil, fmt.Errorf("error parsing JSON: %w", err)
	}
	return &rainfallData, nil
}

// dataStore holds the loaded dataset and reloads it when the file changes.
// The *RainfallData it returns is never modified afterwards, so handlers can
// read it concurrently without locking.
type dataStore struct {
	mu      sync.Mutex
	path    string
	modTime time.Time
	data    *RainfallData
}

var store = &dataStore{path: dataFile}

func (s *dataStore) get() (*RainfallData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	info, err := os.Stat(s.path)
	if err != nil {
		if s.data != nil {
			log.Printf("Warning: cannot stat %s, serving previously loaded data: %v", s.path, err)
			return s.data, nil
		}
		return nil, fmt.Errorf("error reading JSON file: %w", err)
	}
	if s.data != nil && info.ModTime().Equal(s.modTime) {
		return s.data, nil
	}

	data, err := readJSONFile(s.path)
	if err != nil {
		if s.data != nil {
			log.Printf("Warning: reload of %s failed, serving previously loaded data: %v", s.path, err)
			return s.data, nil
		}
		return nil, err
	}
	s.data = data
	s.modTime = info.ModTime()
	log.Printf("Loaded %d rainfall records covering %d years", len(data.Records), len(data.Years))
	return data, nil
}

// loadData fetches the dataset, writing a 500 response if it is unavailable.
func loadData(w http.ResponseWriter) (*RainfallData, bool) {
	data, err := store.get()
	if err != nil {
		log.Printf("Error loading rainfall data: %v", err)
		http.Error(w, "Failed to load rainfall data", http.StatusInternalServerError)
		return nil, false
	}
	return data, true
}

// renderJSON marshals payload to JSON and renders it into the named template
// as .Data. The page is rendered into a buffer first so that any error can
// still be reported with a 500 status.
// assetURL returns the URL for a static file in html/, with a version
// parameter derived from the file's contents (e.g. /html/common.js?v=1a2b3c4d).
// When a file changes its URL changes too, so browsers fetch the new copy
// instead of reusing a stale cached one.
func assetURL(name string) string {
	url := "/html/" + name
	content, err := os.ReadFile(filepath.Join("html", name))
	if err != nil {
		log.Printf("Warning: cannot read static file %s for versioning: %v", name, err)
		return url
	}
	sum := sha256.Sum256(content)
	return url + "?v=" + hex.EncodeToString(sum[:4])
}

func renderJSON(w http.ResponseWriter, templateFile string, payload any) {
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Error marshalling data for %s: %v", templateFile, err)
		http.Error(w, "Failed to encode data", http.StatusInternalServerError)
		return
	}
	// Each page template defines "title" and "scripts" blocks for the shared layout
	t, err := template.New(filepath.Base(layoutTemplate)).
		Funcs(template.FuncMap{"asset": assetURL}).
		ParseFiles(layoutTemplate, templateFile)
	if err != nil {
		log.Printf("Error parsing template %s: %v", templateFile, err)
		http.Error(w, "Failed to parse template", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", struct{ Data template.JS }{Data: template.JS(payloadJSON)}); err != nil {
		log.Printf("Error executing template %s: %v", templateFile, err)
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := buf.WriteTo(w); err != nil {
		log.Printf("Error writing response for %s: %v", templateFile, err)
	}
}

// yearlyTotals returns the total rainfall for every year in the dataset,
// including years with no rain, keyed by year string.
func yearlyTotals(data *RainfallData) []LabelledNumber {
	totals := make(map[string]float64)
	for _, year := range data.Years {
		totals[strconv.Itoa(year)] = 0.0
	}
	for _, record := range data.Records {
		totals[strconv.Itoa(record.Date.Year())] += record.RainfallMM
	}
	slice := make([]LabelledNumber, 0, len(totals))
	for year, total := range totals {
		slice = append(slice, LabelledNumber{Period: year, TotalMM: total})
	}
	return slice
}

// periodAverages groups each calendar month into a period label using bucket
// (e.g. month -> "Q1") and, for each label, returns:
//   - Average: the mean total over every *complete* occurrence of that period
//     in the dataset. Years with no rain in the period count as 0mm, and the
//     current, still-running occurrence is excluded.
//   - LastTotal: the total for the most recent occurrence that has started,
//     which may still be in progress.
func periodAverages(data *RainfallData, now time.Time, bucket func(time.Month) string) []AverageComparison {
	firstMonth := make(map[string]time.Month)
	lastMonth := make(map[string]time.Month)
	for m := time.January; m <= time.December; m++ {
		label := bucket(m)
		if _, ok := firstMonth[label]; !ok {
			firstMonth[label] = m
		}
		lastMonth[label] = m
	}

	type yearPeriod struct {
		year  int
		label string
	}
	totals := make(map[yearPeriod]float64)
	for _, record := range data.Records {
		totals[yearPeriod{record.Date.Year(), bucket(record.Date.Month())}] += record.RainfallMM
	}

	nowYear, nowMonth := now.Year(), now.Month()
	result := make([]AverageComparison, 0, len(firstMonth))
	for label := range firstMonth {
		var sum float64
		count := 0
		for _, year := range data.Years {
			complete := year < nowYear || (year == nowYear && lastMonth[label] < nowMonth)
			if !complete {
				continue
			}
			sum += totals[yearPeriod{year, label}]
			count++
		}
		average := 0.0
		if count > 0 {
			average = sum / float64(count)
		}

		latestYear := nowYear
		if firstMonth[label] > nowMonth {
			latestYear-- // this year's occurrence hasn't started yet
		}

		result = append(result, AverageComparison{
			Period:    label,
			Average:   average,
			LastTotal: totals[yearPeriod{latestYear, label}],
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Period < result[j].Period
	})
	return result
}

func monthBucket(m time.Month) string {
	return fmt.Sprintf("%02d", int(m))
}

func quarterBucket(m time.Month) string {
	return fmt.Sprintf("Q%d", (int(m)-1)/3+1)
}

func halfYearBucket(m time.Month) string {
	if m <= time.June {
		return "H1"
	}
	return "H2"
}

// periodTotals returns the total rainfall for every occurrence of each period
// (e.g. "2024-Q3"), sorted from lowest to highest. Periods with no rain are
// included as 0mm for every year in the dataset, up to and including the
// period that contains now; later periods are left out.
func periodTotals(data *RainfallData, now time.Time, bucket func(time.Month) string) []LabelledNumber {
	nowYear, nowMonth := now.Year(), now.Month()
	totals := make(map[string]float64)
	for _, year := range data.Years {
		if year > nowYear {
			continue
		}
		for m := time.January; m <= time.December; m++ {
			if year == nowYear && m > nowMonth {
				break
			}
			totals[fmt.Sprintf("%04d-%s", year, bucket(m))] = 0.0
		}
	}
	for _, record := range data.Records {
		totals[fmt.Sprintf("%04d-%s", record.Date.Year(), bucket(record.Date.Month()))] += record.RainfallMM
	}

	result := make([]LabelledNumber, 0, len(totals))
	for period, total := range totals {
		result = append(result, LabelledNumber{Period: period, TotalMM: total})
	}
	// Sort by total, breaking ties by period so the order is stable between requests
	sort.Slice(result, func(i, j int) bool {
		if result[i].TotalMM != result[j].TotalMM {
			return result[i].TotalMM < result[j].TotalMM
		}
		return result[i].Period < result[j].Period
	})
	return result
}

func StartHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	totals := yearlyTotals(data)
	// Sort by year
	sort.Slice(totals, func(i, j int) bool {
		return totals[i].Period < totals[j].Period
	})
	renderJSON(w, "html/index.html", totals)
}

// MonthlyData compares the average rainfall for each calendar month with the
// total for the most recent occurrence of that month.
func MonthlyData(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	renderJSON(w, "html/monthly.html", periodAverages(data, time.Now(), monthBucket))
}

// MonthVMonthHandler ranks the total for every month (e.g. 2024-06) from lowest to highest.
func MonthVMonthHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	renderJSON(w, "html/monthcomp.html", periodTotals(data, time.Now(), monthBucket))
}

// QuarterlyData compares the average rainfall for each quarter (Jan-Mar,
// Apr-Jun, Jul-Sep, Oct-Dec) with the total for the most recent occurrence of
// that quarter.
func QuarterlyData(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	renderJSON(w, "html/quarterly.html", periodAverages(data, time.Now(), quarterBucket))
}

// QuarterVQuarterHandler ranks the total for every quarter (e.g. 2024-Q3) from lowest to highest.
func QuarterVQuarterHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	renderJSON(w, "html/quartercomp.html", periodTotals(data, time.Now(), quarterBucket))
}

// HalfYearHandler compares the average rainfall for each half-year (H1:
// Jan-Jun, H2: Jul-Dec) with the total for the most recent occurrence of that
// half-year.
func HalfYearHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	renderJSON(w, "html/halfyear.html", periodAverages(data, time.Now(), halfYearBucket))
}

// HalfYearVHalfYearHandler ranks the total for every half-year (e.g. 2024-H2) from lowest to highest.
func HalfYearVHalfYearHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	renderJSON(w, "html/halfyearcomp.html", periodTotals(data, time.Now(), halfYearBucket))
}

func YearCompHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	totals := yearlyTotals(data)
	// Sort the slice by total rainfall in ascending order
	sort.Slice(totals, func(i, j int) bool {
		return totals[i].TotalMM < totals[j].TotalMM
	})
	renderJSON(w, "html/yearcomp.html", totals)
}

// YearDailyRunningTotals holds the running daily totals for a year
type YearDailyRunningTotals struct {
	Year   int
	Totals []LabelledNumber
}

// Helper function to check if a year is a leap year
func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func YearProgressHandler(w http.ResponseWriter, r *http.Request) {
	data, ok := loadData(w)
	if !ok {
		return
	}
	// Map: year -> date string -> rainfall
	rainByYear := make(map[int]map[string]float64)
	for _, record := range data.Records {
		year := record.Date.Year()
		if rainByYear[year] == nil {
			rainByYear[year] = make(map[string]float64)
		}
		rainByYear[year][record.Date.Format("2006-01-02")] += record.RainfallMM
	}
	now := time.Now()
	// For each year in the dataset (including years with no rain), compute the
	// running total from 1 Jan up to today's day-of-year. data.Years is sorted,
	// so the result is in ascending year order.
	yearlyProgressSlice := make([]YearDailyRunningTotals, 0, len(data.Years))
	for _, year := range data.Years {
		if year > now.Year() {
			continue
		}
		rainByDate := rainByYear[year] // nil for a year with no rain; lookups return 0
		var runningTotal float64
		var totals []LabelledNumber

		startDate := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
		endDate := time.Date(year, now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		// Handle leap year edge case for Feb 29
		if now.Month() == time.February && now.Day() == 29 && !isLeapYear(year) {
			endDate = time.Date(year, time.February, 28, 0, 0, 0, 0, time.UTC)
		}

		for d := startDate; !d.After(endDate); d = d.AddDate(0, 0, 1) {
			runningTotal += rainByDate[d.Format("2006-01-02")]
			totals = append(totals, LabelledNumber{
				Period:  d.Format("01-02"), // MM-DD
				TotalMM: runningTotal,
			})
		}

		yearlyProgressSlice = append(yearlyProgressSlice, YearDailyRunningTotals{
			Year:   year,
			Totals: totals,
		})
	}
	renderJSON(w, "html/yearprogress.html", yearlyProgressSlice)
}

// noCache makes browsers check with the server before reusing a cached
// response. Unchanged files are answered with a cheap 304 Not Modified.
func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// newRouter returns the app's routes. Static files under /html/ are served
// from the html directory inside dir.
func newRouter(dir string) *mux.Router {
	// StrictSlash redirects e.g. /monthly to /monthly/ rather than returning 404
	r := mux.NewRouter().StrictSlash(true)
	r.PathPrefix("/html/").Handler(noCache(http.StripPrefix("/", http.FileServer(http.Dir(dir)))))
	r.HandleFunc("/", StartHandler)
	r.HandleFunc("/yearcomp/", YearCompHandler)
	r.HandleFunc("/yearprogress/", YearProgressHandler)
	r.HandleFunc("/monthly/", MonthlyData)
	r.HandleFunc("/quarterly/", QuarterlyData)
	r.HandleFunc("/monthcomp/", MonthVMonthHandler)
	r.HandleFunc("/quartercomp/", QuarterVQuarterHandler)
	r.HandleFunc("/halfyear/", HalfYearHandler)
	r.HandleFunc("/halfyearcomp/", HalfYearVHalfYearHandler)
	return r
}

func main() {
	var dir, addr string
	flag.StringVar(&dir, "dir", ".", "directory containing the html/ static files")
	flag.StringVar(&addr, "addr", "0.0.0.0:6655", "address to listen on")
	flag.Parse()

	// Load the data once at startup so a missing or broken file is reported immediately.
	if _, err := store.get(); err != nil {
		log.Fatalf("Failed to load %s: %v", dataFile, err)
	}

	srv := &http.Server{
		Handler: newRouter(dir),
		Addr:    addr,
		// Good practice: enforce timeouts for servers you create!
		WriteTimeout: 15 * time.Second,
		ReadTimeout:  15 * time.Second,
	}
	log.Printf("Starting server at %s", addr)
	log.Fatal(srv.ListenAndServe())
}

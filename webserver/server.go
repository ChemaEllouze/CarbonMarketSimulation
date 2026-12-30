// Package webserver serves the dashboard and streams the simulation to it (D17).
package webserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"carbonmarket/output"
	"carbonmarket/scenario"
)

// WebServer streams the simulation to the dashboard (D17).
type WebServer struct {
	addr            string
	assets          fs.FS
	resultsDir      string
	defaultScenario scenario.Scenario
	presets         []scenario.Scenario
	studies         map[string]func() (any, error)
	predict         func(from, to, calibrationYears int) (any, error)
	predictions     map[[3]int]func() (any, error)
	run             func(scenario.Scenario) error
	realPrices      func(scenario.Scenario) ([]string, []float64, error)
	real            realSeries
	running         bool
	turnsPerSecond  float64
	paused          bool
	clients         map[chan []byte]struct{}
	mu              sync.Mutex
}

// NewWebServer creates the server without starting it.
func NewWebServer(addr string, assets fs.FS, resultsDir string, defaultScenario scenario.Scenario, run func(scenario.Scenario) error, turnsPerSecond float64) *WebServer {
	if turnsPerSecond <= 0 {
		turnsPerSecond = 1
	}
	return &WebServer{
		addr:            addr,
		assets:          assets,
		resultsDir:      resultsDir,
		defaultScenario: defaultScenario,
		run:             run,
		running:         false,
		turnsPerSecond:  turnsPerSecond,
		paused:          false,
		clients:         make(map[chan []byte]struct{}),
	}
}

// Start starts the HTTP server without blocking.
func (w *WebServer) Start() error {
	mux := w.routes()

	listener, err := net.Listen("tcp", w.addr)
	if err != nil {
		return err
	}
	go http.Serve(listener, mux)
	return nil
}

// routes builds the route table.
func (w *WebServer) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(w.assets)))
	mux.HandleFunc("GET /events", w.handleEvents)
	mux.HandleFunc("POST /api/control", w.handleControl)
	mux.HandleFunc("GET /api/results", w.handleResults)
	mux.HandleFunc("GET /results/", w.handleResultFiles)
	mux.HandleFunc("GET /api/scenario", w.handleScenario)
	mux.HandleFunc("GET /api/scenarios", w.handleScenarios)
	mux.HandleFunc("POST /api/scenario/validate", w.handleValidate)
	mux.HandleFunc("POST /api/run", w.handleRun)
	mux.HandleFunc("GET /api/study/{name}", w.handleStudy)
	mux.HandleFunc("GET /api/prediction", w.handlePrediction)
	return mux
}

// OnTurn sends a turn report to the connected pages.
func (w *WebServer) OnTurn(r output.TurnReport) {
	data, err := json.Marshal(w.withRealPrice(r))
	if err == nil {
		w.broadcast([]byte(fmt.Sprintf("data: %s\n\n", data)))
	}

	for {
		w.mu.Lock()
		paused := w.paused
		w.mu.Unlock()
		if !paused {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	w.mu.Lock()
	turnsPerSecond := w.turnsPerSecond
	w.mu.Unlock()
	time.Sleep(time.Duration(float64(time.Second) / turnsPerSecond))
}

// OnEnd tells the connected pages that the simulation ended.
func (w *WebServer) OnEnd() {
	w.mu.Lock()
	defer w.mu.Unlock()

	for client := range w.clients {
		close(client)
		delete(w.clients, client)
	}
}

// broadcast sends a formatted SSE message to every page.
func (w *WebServer) broadcast(message []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()

	for client := range w.clients {
		select {
		case client <- message:
		default:
		}
	}
}

// reportRunError reports the failure of a simulation started by /api/run.
func (w *WebServer) reportRunError(scenarioName string, err error) {
	log.Printf("simulation %q: %v", scenarioName, err)

	data, _ := json.Marshal(map[string]string{"message": err.Error()})
	w.broadcast([]byte(fmt.Sprintf("event: simulationError\ndata: %s\n\n", data)))
}

// handleEvents serves GET /events.
func (w *WebServer) handleEvents(writer http.ResponseWriter, request *http.Request) {
	flusher, ok := writer.(http.Flusher)
	if !ok {
		http.Error(writer, "streaming not supported", http.StatusInternalServerError)
		return
	}

	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.WriteHeader(http.StatusOK)
	flusher.Flush()

	client := make(chan []byte, 16)
	w.mu.Lock()
	w.clients[client] = struct{}{}
	w.mu.Unlock()

	defer func() {
		w.mu.Lock()
		delete(w.clients, client)
		w.mu.Unlock()
	}()

	for {
		select {
		case message, open := <-client:
			if !open {
				fmt.Fprint(writer, "event: end\ndata: {}\n\n")
				flusher.Flush()
				return
			}
			writer.Write(message)
			flusher.Flush()
		case <-request.Context().Done():
			return
		}
	}
}

// controlRequest is the body of POST /api/control (D17).
type controlRequest struct {
	TurnsPerSecond *float64 `json:"turnsPerSecond"`
	Paused         *bool    `json:"paused"`
}

// handleControl serves POST /api/control.
func (w *WebServer) handleControl(writer http.ResponseWriter, request *http.Request) {
	var control controlRequest
	body := http.MaxBytesReader(writer, request.Body, 1024)
	if err := json.NewDecoder(body).Decode(&control); err != nil {
		http.Error(writer, "invalid JSON body", http.StatusBadRequest)
		return
	}

	if control.TurnsPerSecond != nil && *control.TurnsPerSecond <= 0 {
		http.Error(writer, "turnsPerSecond must be greater than 0", http.StatusBadRequest)
		return
	}

	w.mu.Lock()
	if control.TurnsPerSecond != nil {
		w.turnsPerSecond = *control.TurnsPerSecond
	}
	if control.Paused != nil {
		w.paused = *control.Paused
	}
	w.mu.Unlock()

	writer.WriteHeader(http.StatusNoContent)
}

// handleResults serves GET /api/results.
func (w *WebServer) handleResults(writer http.ResponseWriter, request *http.Request) {
	entries, err := os.ReadDir(w.resultsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		http.Error(writer, "cannot read the results", http.StatusInternalServerError)
		return
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(names)
}

// handleResultFiles serves GET /results/<folder>/<file>.
func (w *WebServer) handleResultFiles(writer http.ResponseWriter, request *http.Request) {
	root, err := os.OpenRoot(w.resultsDir)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer root.Close()

	if strings.EqualFold(path.Ext(request.URL.Path), ".csv") {
		writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	}

	files := http.FileServerFS(root.FS())
	http.StripPrefix("/results/", files).ServeHTTP(writer, request)
}

// handleScenario serves GET /api/scenario.
func (w *WebServer) handleScenario(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "application/json")

	json.NewEncoder(writer).Encode(w.defaultScenario)
}

// SetPresets sets the scenarios offered as presets.
func (w *WebServer) SetPresets(presets []scenario.Scenario) {
	w.presets = append([]scenario.Scenario(nil), presets...)
}

// handleScenarios serves GET /api/scenarios.
func (w *WebServer) handleScenarios(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "application/json")

	presets := w.presets
	if len(presets) == 0 {
		presets = []scenario.Scenario{w.defaultScenario}
	}

	json.NewEncoder(writer).Encode(presets)
}

// validationResponse is the body returned by POST /api/scenario/validate.
type validationResponse struct {
	Valid   bool   `json:"valid"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message,omitempty"`

	Scenario *scenario.Scenario `json:"scenario,omitempty"`
}

// handleValidate serves POST /api/scenario/validate.
func (w *WebServer) handleValidate(writer http.ResponseWriter, request *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, 1<<20))
	if err != nil {
		http.Error(writer, "request body unreadable or too large", http.StatusBadRequest)
		return
	}

	parsed, err := scenario.Parse(data)
	response := validationResponse{Valid: true, Scenario: &parsed}
	if err != nil {
		response = validationResponse{Message: err.Error()}
		var fieldError *scenario.FieldError
		if errors.As(err, &fieldError) {
			response.Field = fieldError.Field
			response.Message = fieldError.Message
		}
	}
	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(response)
}

// handleRun serves POST /api/run.
func (w *WebServer) handleRun(writer http.ResponseWriter, request *http.Request) {
	if w.run == nil {
		http.Error(writer, "running simulations is not available", http.StatusServiceUnavailable)
		return
	}

	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, 1<<20))
	if err != nil {
		http.Error(writer, "request body unreadable or too large", http.StatusBadRequest)
		return
	}
	s, err := scenario.Parse(data)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}

	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		http.Error(writer, "a simulation is already running", http.StatusConflict)
		return
	}
	w.running = true
	w.paused = false
	w.real = w.loadRealPrices(s)
	w.mu.Unlock()

	go func() {
		err := w.run(s)
		w.mu.Lock()
		w.running = false
		w.mu.Unlock()
		if err != nil {
			w.reportRunError(s.Name, err)
		}
	}()

	writer.WriteHeader(http.StatusAccepted)
}

// realSeries holds the date and real price of each turn.
type realSeries struct {
	dates  []string
	prices []float64
	err    string
}

// liveReport is a turn report with its real date and price.
type liveReport struct {
	output.TurnReport
	Date           string   `json:"date,omitempty"`
	RealPrice      *float64 `json:"realPrice,omitempty"`
	RealPriceError string   `json:"realPriceError,omitempty"`
}

// SetRealPrices sets the function that reads real prices.
func (w *WebServer) SetRealPrices(realPrices func(scenario.Scenario) ([]string, []float64, error)) {
	w.realPrices = realPrices
}

// comparesWithReality reports whether a scenario was tuned on a real period.
func comparesWithReality(name string) bool {
	return strings.HasPrefix(name, "episode-") || strings.HasPrefix(name, "forecast")
}

// loadRealPrices reads the real prices of a simulation about to start.
func (w *WebServer) loadRealPrices(s scenario.Scenario) realSeries {
	if w.realPrices == nil || !comparesWithReality(s.Name) {
		return realSeries{}
	}
	dates, prices, err := w.realPrices(s)
	if err != nil {
		log.Printf("real prices: %v", err)
		return realSeries{err: "real price unavailable, check the price file and the date of turn 1"}
	}
	return realSeries{dates: dates, prices: prices}
}

// withRealPrice adds the real date and price to a report.
func (w *WebServer) withRealPrice(r output.TurnReport) liveReport {
	w.mu.Lock()
	real := w.real
	w.mu.Unlock()
	report := liveReport{TurnReport: r, RealPriceError: real.err}
	if index := r.Turn - 1; index >= 0 && index < len(real.prices) {
		report.Date = real.dates[index]
		report.RealPrice = &real.prices[index]
	}
	return report
}

// SetStudies sets the studies of the Comparison page.
func (w *WebServer) SetStudies(studies map[string]func() (any, error)) {
	w.studies = studies
}

// handleStudy serves GET /api/study/<name>.
func (w *WebServer) handleStudy(writer http.ResponseWriter, request *http.Request) {
	run, ok := w.studies[request.PathValue("name")]
	if !ok {
		http.NotFound(writer, request)
		return
	}

	result, err := run()
	if err != nil {
		log.Printf("study %q: %v", request.PathValue("name"), err)
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}

	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(result)
}

// SetPrediction sets the function that computes a prediction.
func (w *WebServer) SetPrediction(predict func(from, to, calibrationYears int) (any, error)) {
	w.predict = predict
	w.predictions = make(map[[3]int]func() (any, error))
}

// Bounds of GET /api/prediction.
const (
	firstPredictionYear = 2005
	lastPredictionYear  = 2100
	maxCalibrationYears = 5
)

// handlePrediction serves GET /api/prediction.
func (w *WebServer) handlePrediction(writer http.ResponseWriter, request *http.Request) {
	if w.predict == nil {
		http.NotFound(writer, request)
		return
	}

	query := request.URL.Query()
	from, err := queryInt(query.Get("from"), "from", 0, firstPredictionYear, lastPredictionYear)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	to, err := queryInt(query.Get("to"), "to", 0, firstPredictionYear, lastPredictionYear)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	calibration, err := queryInt(query.Get("calibration"), "calibration", 2, 1, maxCalibrationYears)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}

	key := [3]int{from, to, calibration}
	w.mu.Lock()
	compute, ok := w.predictions[key]
	if !ok {
		compute = sync.OnceValues(func() (any, error) { return w.predict(from, to, calibration) })
		w.predictions[key] = compute
	}
	w.mu.Unlock()

	result, err := compute()
	if err != nil {
		log.Printf("prediction %d-%d: %v", from, to, err)
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}

	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(result)
}

// queryInt reads an integer query parameter.
func queryInt(text, name string, fallback, low, high int) (int, error) {
	if text == "" {
		if fallback == 0 {
			return 0, fmt.Errorf("parameter %s is required", name)
		}
		return fallback, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil || value < low || value > high {
		return 0, fmt.Errorf("%s must be a number between %d and %d", name, low, high)
	}
	return value, nil
}

// Command carbonmarket runs a carbon market simulation or serves its dashboard.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"path/filepath"
	"sync"
	"time"

	"carbonmarket/orchestrator"
	"carbonmarket/output"
	"carbonmarket/recording"
	"carbonmarket/scenario"
	"carbonmarket/study"
	"carbonmarket/webserver"
)

//go:embed web
var webAssets embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP address for the dashboard")
	scenarioPath := flag.String("scenario", "", "validated scenario JSON; omit to serve the dashboard")
	seed := flag.Int64("seed", 0, "override the scenario seed")
	resultsDir := flag.String("results", "results", "base directory for simulation results")
	dashboardScenario := flag.String("dashboard-scenario", defaultScenarioPath, "scenario JSON the dashboard starts from")
	flag.Parse()

	if *scenarioPath != "" {
		runScenario(*scenarioPath, *seed, *resultsDir)
		return
	}

	if err := serveDashboard(*addr, *resultsDir, *dashboardScenario); err != nil {
		log.Fatalf("serve dashboard: %v", err)
	}
}

// defaultScenarioPath is the scenario the dashboard starts from.
const defaultScenarioPath = "scenario/episode-2024-2026-current-market.json"

// Comparison study inputs.
const (
	rulesDir   = "scenario/rules"
	studySeeds = 30
)

// studies builds the studies of the Comparison page.
func studies() map[string]func() (any, error) {
	return map[string]func() (any, error){
		"rules":    sync.OnceValues(func() (any, error) { return study.Rules(rulesDir, studySeeds) }),
		"episodes": sync.OnceValues(func() (any, error) { return study.Episodes(presetsDir, studySeeds) }),
	}
}

// Prediction inputs.
const (
	predictionBasePath  = "scenario/forecasts/forecast-2027.json"
	predictionReference = 2027
	pricesPath          = "data/eua_prices.csv"
	rulesPath           = "data/eu-rules.json"
)

// prediction builds the handler of GET /api/prediction.
func prediction() (func(from, to, calibrationYears int) (any, error), error) {
	base, err := scenario.LoadFromFile(predictionBasePath)
	if err != nil {
		return nil, err
	}

	return func(from, to, calibrationYears int) (any, error) {
		request := study.PredictionRequest{From: from, To: to, CalibrationYears: calibrationYears, Seeds: studySeeds}
		return study.Predict(base, predictionReference, pricesPath, rulesPath, request)
	}, nil
}

// presetsDir holds the scenarios offered as presets.
const presetsDir = "scenario"

// initialTurnsPerSecond is the starting display speed.
const initialTurnsPerSecond = 5

// serveDashboard serves the dashboard and runs the simulations it requests.
func serveDashboard(addr string, resultsDir string, scenarioPath string) error {
	assets, err := fs.Sub(webAssets, "web")
	if err != nil {
		return err
	}

	defaultScenario, err := scenario.LoadFromFile(scenarioPath)
	if err != nil {
		return err
	}

	var server *webserver.WebServer
	run := func(s scenario.Scenario) error {
		recorder, err := runSimulation(s, resultsDir, time.Now(), server)
		if err != nil {
			return err
		}
		log.Printf("simulation complete; results: %s", recorder.OutputDir())
		return nil
	}

	server = webserver.NewWebServer(addr, assets, resultsDir, defaultScenario, run, initialTurnsPerSecond)
	presets, err := loadPresets(presetsDir, defaultScenario)
	if err != nil {
		return err
	}
	server.SetPresets(presets)
	server.SetStudies(studies())
	server.SetRealPrices(study.RealPrices)
	predict, err := prediction()
	if err != nil {
		return err
	}
	server.SetPrediction(predict)
	if err := server.Start(); err != nil {
		return err
	}
	log.Printf("dashboard available at http://%s/", addr)

	select {}
}

// loadPresets loads every scenario of presetsDir.
func loadPresets(dir string, first scenario.Scenario) ([]scenario.Scenario, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}

	presets := []scenario.Scenario{first}
	for _, path := range paths {
		s, err := scenario.LoadFromFile(path)
		if err != nil {
			return nil, err
		}
		if s.Name != first.Name {
			presets = append(presets, s)
		}
	}
	return presets, nil
}

func runScenario(path string, seed int64, resultsDir string) {
	s, err := scenario.LoadFromFile(path)
	if err != nil {
		log.Fatalf("load scenario: %v", err)
	}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "seed" {
			s.Seed = seed
		}
	})

	recorder, err := runSimulation(s, resultsDir, time.Now())
	if err != nil {
		log.Fatalf("simulation results incomplete: %v", err)
	}
	log.Printf("simulation complete; results: %s", recorder.OutputDir())
}

// runSimulation runs a whole simulation and waits for its end.
func runSimulation(s scenario.Scenario, resultsDir string, started time.Time, extraObservers ...output.Observer) (*recording.Recorder, error) {
	recorder, err := recording.NewRecorder(resultsDir, s, started)
	if err != nil {
		return nil, err
	}
	simulation := orchestrator.NewOrchestrator(s)
	simulation.AddObserver(recorder)
	for _, observer := range extraObservers {
		simulation.AddObserver(observer)
	}
	simulation.Run()
	return recorder, recorder.Err()
}

package webserver

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"carbonmarket/output"
	"carbonmarket/scenario"
)

func TestRoutesServeDashboardAndAssets(t *testing.T) {
	handler := NewWebServer("", fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>Dashboard</title>")},
		"app.css":    &fstest.MapFile{Data: []byte("body { color: red; }")},
		"js/app.js":  &fstest.MapFile{Data: []byte("console.log('dashboard')")},
	}, "", scenario.Scenario{}, nil, 1).routes()

	tests := []struct {
		path string
		want string
	}{
		{path: "/", want: "<title>Dashboard</title>"},
		{path: "/app.css", want: "body { color: red; }"},
		{path: "/js/app.js", want: "console.log('dashboard')"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			if body := response.Body.String(); body == "" || !strings.Contains(body, test.want) {
				t.Fatalf("body = %q, want it to contain %q", body, test.want)
			}
		})
	}
}

// TestEventsStreamsTurnsThenEnd: GET /events sends each turn, then the end message (D17).
func TestEventsStreamsTurnsThenEnd(t *testing.T) {
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, nil, 1000)
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	client := httpServer.Client()
	client.Timeout = 5 * time.Second
	response, err := client.Get(httpServer.URL + "/events")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer response.Body.Close()
	if got := response.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want %q", got, "text/event-stream")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		server.mu.Lock()
		connected := len(server.clients)
		server.mu.Unlock()
		if connected == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the page was not registered in clients")
		}
		time.Sleep(5 * time.Millisecond)
	}

	server.OnTurn(output.TurnReport{Turn: 1})
	server.OnTurn(output.TurnReport{Turn: 2})
	server.OnEnd()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read /events: %v", err)
	}
	var messages []string
	for _, line := range strings.Split(string(body), "\n") {
		if line != "" {
			messages = append(messages, line)
		}
	}
	want := []string{`data: {"turn":1,`, `data: {"turn":2,`, "event: end", "data: {}"}
	if len(messages) != len(want) {
		t.Fatalf("messages = %q, want %d lines starting with %q", messages, len(want), want)
	}
	for i := range want {
		if !strings.HasPrefix(messages[i], want[i]) {
			t.Fatalf("message %d = %q, want it to start with %q", i, messages[i], want[i])
		}
	}
}

// TestControlUpdatesOnlySentFieldsAndRejectsInvalidInput: POST /api/control sets the speed and pause, and rejects invalid input (D17).
func TestControlUpdatesOnlySentFieldsAndRejectsInvalidInput(t *testing.T) {
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, nil, 1)
	handler := server.routes()

	steps := []struct {
		name               string
		method             string
		body               string
		wantCode           int
		wantTurnsPerSecond float64
		wantPaused         bool
	}{
		{"both fields", http.MethodPost, `{"turnsPerSecond": 5, "paused": false}`, http.StatusNoContent, 5, false},
		{"pause seule", http.MethodPost, `{"paused": true}`, http.StatusNoContent, 5, true},
		{"vitesse seule", http.MethodPost, `{"turnsPerSecond": 10}`, http.StatusNoContent, 10, true},
		{"vitesse nulle", http.MethodPost, `{"turnsPerSecond": 0}`, http.StatusBadRequest, 10, true},
		{"negative speed", http.MethodPost, `{"turnsPerSecond": -2}`, http.StatusBadRequest, 10, true},
		{"invalid JSON", http.MethodPost, `not json`, http.StatusBadRequest, 10, true},
		{"wrong method", http.MethodPut, `{"turnsPerSecond": 3}`, http.StatusMethodNotAllowed, 10, true},
	}
	for _, step := range steps {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(step.method, "/api/control", strings.NewReader(step.body)))

		server.mu.Lock()
		turnsPerSecond, paused := server.turnsPerSecond, server.paused
		server.mu.Unlock()

		if response.Code != step.wantCode {
			t.Errorf("%s: status = %d, want %d", step.name, response.Code, step.wantCode)
		}
		if turnsPerSecond != step.wantTurnsPerSecond || paused != step.wantPaused {
			t.Errorf("%s: turnsPerSecond = %v, paused = %v ; want %v, %v",
				step.name, turnsPerSecond, paused, step.wantTurnsPerSecond, step.wantPaused)
		}
	}
}

// TestResultsListsOnlySimulationFolders: GET /api/results lists only simulation folders (D17, D18).
func TestResultsListsOnlySimulationFolders(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	empty := t.TempDir()
	filled := t.TempDir()
	for _, name := range []string{"2026-12-11_15h02_reference_seed7", "2026-12-11_14h30_reference_seed42"} {
		if err := os.Mkdir(filepath.Join(filled, name), 0o755); err != nil {
			t.Fatalf("create folder: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(filled, "notes.txt"), []byte("not a simulation"), 0o644); err != nil {
		t.Fatalf("create file: %v", err)
	}

	cases := []struct {
		name       string
		resultsDir string
		want       string
	}{
		{"missing folder", missing, `[]`},
		{"empty folder", empty, `[]`},
		{"deux dossiers et un fichier", filled, `["2026-12-11_14h30_reference_seed42","2026-12-11_15h02_reference_seed7"]`},
	}
	for _, c := range cases {
		server := NewWebServer("", fstest.MapFS{}, c.resultsDir, scenario.Scenario{}, nil, 1)
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/results", nil))

		if response.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want %d", c.name, response.Code, http.StatusOK)
		}
		if got := response.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("%s: Content-Type = %q, want %q", c.name, got, "application/json")
		}
		if got := strings.TrimSpace(response.Body.String()); got != c.want {
			t.Errorf("%s: body = %s, want %s", c.name, got, c.want)
		}
	}
}

// TestResultFilesServesSavedFilesWithoutLeavingResultsDir: GET /results/<folder>/<file> serves saved files and nothing outside resultsDir.
func TestResultFilesServesSavedFilesWithoutLeavingResultsDir(t *testing.T) {
	base := t.TempDir()
	resultsDir := filepath.Join(base, "results")
	simulation := filepath.Join(resultsDir, "2026-12-11_14h30_reference_seed42")
	if err := os.MkdirAll(simulation, 0o755); err != nil {
		t.Fatalf("create folders: %v", err)
	}
	files := map[string]string{
		filepath.Join(base, "secret.txt"):         "SECRET",
		filepath.Join(simulation, "ticks.csv"):    "turn,year,price\n1,1,80.5\n",
		filepath.Join(simulation, "summary.json"): `{"finalPrice":80.5}`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	if err := os.Symlink(filepath.Join(base, "secret.txt"), filepath.Join(simulation, "link.txt")); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	get := func(resultsDir, path string) *httptest.ResponseRecorder {
		server := NewWebServer("", fstest.MapFS{}, resultsDir, scenario.Scenario{}, nil, 1)
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}
	prefix := "/results/2026-12-11_14h30_reference_seed42/"

	served := []struct {
		file, wantType, wantBody string
	}{
		{"ticks.csv", "text/csv; charset=utf-8", "turn,year,price\n1,1,80.5\n"},
		{"summary.json", "application/json", `{"finalPrice":80.5}`},
	}
	for _, s := range served {
		response := get(resultsDir, prefix+s.file)
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != s.wantType || response.Body.String() != s.wantBody {
			t.Errorf("%s: status = %d, Content-Type = %q, body = %q ; want 200, %q, %q",
				s.file, response.Code, response.Header().Get("Content-Type"), response.Body.String(), s.wantType, s.wantBody)
		}
	}

	if response := get(resultsDir, prefix+"absent.csv"); response.Code != http.StatusNotFound {
		t.Errorf("absent.csv: status = %d, want %d", response.Code, http.StatusNotFound)
	}

	for _, path := range []string{"/results/../secret.txt", "/results/%2e%2e/secret.txt", prefix + "link.txt"} {
		response := get(resultsDir, path)
		if response.Code == http.StatusOK || strings.Contains(response.Body.String(), "SECRET") {
			t.Errorf("%s: status = %d, body = %q ; secret.txt must not be served", path, response.Code, response.Body.String())
		}
	}

	if response := get(filepath.Join(base, "absent"), prefix+"ticks.csv"); response.Code != http.StatusNotFound {
		t.Errorf("missing resultsDir: status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

// TestScenarioReturnsDefaultScenarioThatParsesBack: GET /api/scenario returns the starting scenario in a form POST /api/run accepts.
func TestScenarioReturnsDefaultScenarioThatParsesBack(t *testing.T) {
	reference, err := scenario.LoadFromFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("load reference scenario: %v", err)
	}

	server := NewWebServer("", fstest.MapFS{}, "", reference, nil, 1)
	response := httptest.NewRecorder()
	server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/scenario", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/json")
	}

	parsed, err := scenario.Parse(response.Body.Bytes())
	if err != nil {
		t.Fatalf("scenario.Parse(response) error = %v", err)
	}
	if !reflect.DeepEqual(parsed, reference) {
		t.Errorf("parsed scenario differs from the default scenario:\n got  %+v\n want %+v", parsed, reference)
	}
}

// TestRunLaunchesOneSimulationAtATime: POST /api/run starts one simulation at a time.
func TestRunLaunchesOneSimulationAtATime(t *testing.T) {
	body, err := os.ReadFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("read reference scenario: %v", err)
	}
	reference, err := scenario.Parse(body)
	if err != nil {
		t.Fatalf("parse reference scenario: %v", err)
	}
	post := func(server *WebServer, body string) int {
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(body)))
		return response.Code
	}

	if code := post(NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, nil, 1), string(body)); code != http.StatusServiceUnavailable {
		t.Errorf("without run: status = %d, want %d", code, http.StatusServiceUnavailable)
	}

	started := make(chan scenario.Scenario, 2)
	finish := make(chan error)
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, func(s scenario.Scenario) error {
		started <- s
		return <-finish
	}, 1)
	waitStarted := func(step string) scenario.Scenario {
		select {
		case s := <-started:
			return s
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: run was not called", step)
			return scenario.Scenario{}
		}
	}
	notStarted := func(step string) {
		select {
		case <-started:
			t.Errorf("%s: run was called, want no launch", step)
		case <-time.After(50 * time.Millisecond):
		}
	}
	state := func() (running, paused bool) {
		server.mu.Lock()
		defer server.mu.Unlock()
		return server.running, server.paused
	}
	waitStopped := func(step string) {
		deadline := time.Now().Add(2 * time.Second)
		for running, _ := state(); running; running, _ = state() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: running is still true", step)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	if code := post(server, `{"nmae":"faute"}`); code != http.StatusBadRequest {
		t.Errorf("invalid scenario: status = %d, want %d", code, http.StatusBadRequest)
	}
	notStarted("invalid scenario")

	server.mu.Lock()
	server.paused = true
	server.mu.Unlock()
	if code := post(server, string(body)); code != http.StatusAccepted {
		t.Fatalf("first launch: status = %d, want %d", code, http.StatusAccepted)
	}
	if got := waitStarted("first launch"); !reflect.DeepEqual(got, reference) {
		t.Errorf("first launch: run received %+v, want %+v", got, reference)
	}
	if running, paused := state(); !running || paused {
		t.Errorf("first launch: running = %v, paused = %v ; want true, false", running, paused)
	}

	if code := post(server, string(body)); code != http.StatusConflict {
		t.Errorf("second launch: status = %d, want %d", code, http.StatusConflict)
	}
	notStarted("second launch")

	finish <- errors.New("simulated failure")
	waitStopped("after failure")

	if code := post(server, string(body)); code != http.StatusAccepted {
		t.Fatalf("launch after the end: status = %d, want %d", code, http.StatusAccepted)
	}
	waitStarted("launch after the end")
	finish <- nil
	waitStopped("after normal end")
}

// TestRunFailureIsSentToPagesAsSimulationError: a failed simulation is reported to the pages connected to /events.
func TestRunFailureIsSentToPagesAsSimulationError(t *testing.T) {
	body, err := os.ReadFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("read reference scenario: %v", err)
	}
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, func(scenario.Scenario) error {
		return errors.New(`create simulation folder "results/x": file exists`)
	}, 1000)
	httpServer := httptest.NewServer(server.routes())
	defer httpServer.Close()

	client := httpServer.Client()
	client.Timeout = 5 * time.Second
	response, err := client.Get(httpServer.URL + "/events")
	if err != nil {
		t.Fatalf("GET /events: %v", err)
	}
	defer response.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		server.mu.Lock()
		connected := len(server.clients)
		server.mu.Unlock()
		if connected == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the page was not registered in clients")
		}
		time.Sleep(5 * time.Millisecond)
	}

	run := func() int {
		launch, err := client.Post(httpServer.URL+"/api/run", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatalf("POST /api/run: %v", err)
		}
		launch.Body.Close()
		return launch.StatusCode
	}
	if code := run(); code != http.StatusAccepted {
		t.Fatalf("launch: status = %d, want %d", code, http.StatusAccepted)
	}

	lines := bufio.NewScanner(response.Body)
	var previous string
	for lines.Scan() {
		line := lines.Text()
		if previous == "event: simulationError" {
			want := `data: {"message":"create simulation folder \"results/x\": file exists"}`
			if line != want {
				t.Fatalf("error data = %q, want %q", line, want)
			}
			break
		}
		if strings.HasPrefix(line, "data: {\"turn\"") || line == "event: end" {
			t.Fatalf("unexpected message before the error: %q", line)
		}
		previous = line
	}
	if err := lines.Err(); err != nil || previous != "event: simulationError" {
		t.Fatalf("simulationError not received (last line %q, err %v)", previous, err)
	}

	if code := run(); code != http.StatusAccepted {
		t.Errorf("launch right after the error: status = %d, want %d", code, http.StatusAccepted)
	}
}

// TestScenariosListsPresetsInOrderOrFallsBackToDefault: GET /api/scenarios lists the presets in order, or only the starting scenario.
func TestScenariosListsPresetsInOrderOrFallsBackToDefault(t *testing.T) {
	reference, err := scenario.LoadFromFile("../scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatalf("load reference scenario: %v", err)
	}
	crisis, err := scenario.LoadFromFile("../scenario/crisis-and-reform.json")
	if err != nil {
		t.Fatalf("load crisis-and-reform scenario: %v", err)
	}
	names := func(server *WebServer) []string {
		t.Helper()
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/scenarios", nil))
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("status = %d, Content-Type = %q", response.Code, response.Header().Get("Content-Type"))
		}
		var raw []json.RawMessage
		if err := json.Unmarshal(response.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode list: %v", err)
		}
		var got []string
		for _, item := range raw {
			parsed, err := scenario.Parse(item)
			if err != nil {
				t.Fatalf("preset does not parse back: %v", err)
			}
			got = append(got, parsed.Name)
		}
		return got
	}

	if got := names(NewWebServer("", fstest.MapFS{}, "", reference, nil, 1)); !reflect.DeepEqual(got, []string{reference.Name}) {
		t.Errorf("without presets = %v, want [%s]", got, reference.Name)
	}

	server := NewWebServer("", fstest.MapFS{}, "", reference, nil, 1)
	presets := []scenario.Scenario{reference, crisis}
	server.SetPresets(presets)
	if got := names(server); !reflect.DeepEqual(got, []string{reference.Name, "crisis-and-reform"}) {
		t.Errorf("with presets = %v, want [%s crisis-and-reform]", got, reference.Name)
	}

	presets[0].Name = "modified"
	if got := names(server); got[0] != reference.Name {
		t.Errorf("after caller change = %v, want %s first", got, reference.Name)
	}
}

// TestValidateNamesTheFaultyField: POST /api/scenario/validate names the faulty field.
func TestValidateNamesTheFaultyField(t *testing.T) {
	data, err := os.ReadFile("../scenario/crisis-and-reform.json")
	if err != nil {
		t.Fatal(err)
	}
	launched := false
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, func(scenario.Scenario) error {
		launched = true
		return nil
	}, 1)
	validate := func(body string) validationResponse {
		t.Helper()
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/scenario/validate", strings.NewReader(body)))
		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("status = %d, Content-Type = %q", response.Code, response.Header().Get("Content-Type"))
		}
		var got validationResponse
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response %q: %v", response.Body.String(), err)
		}
		return got
	}

	parsed, err := scenario.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := validate(string(data)); !got.Valid || got.Field != "" || got.Message != "" || got.Scenario == nil || !reflect.DeepEqual(*got.Scenario, parsed) {
		t.Errorf("valid scenario = %+v, want valid with the parsed scenario", got)
	}

	broken := strings.Replace(string(data), `"end": 140`, `"end": 400`, 1)
	want := validationResponse{Field: "shock.end", Message: "must be at most 250, the last turn of the simulation"}
	if got := validate(broken); got != want {
		t.Errorf("broken shock = %+v, want %+v", got, want)
	}

	if got := validate(`{"name": `); got.Valid || got.Field != "" || got.Message == "" {
		t.Errorf("malformed JSON = %+v, want invalid with a message and no field", got)
	}

	if launched {
		t.Error("validate launched a simulation")
	}
}

// TestStudyReturnsResultOrError: GET /api/study/<name> returns the result, 500 with the cause, or 404.
func TestStudyReturnsResultOrError(t *testing.T) {
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, nil, 1)
	server.SetStudies(map[string]func() (any, error){
		"rules":    func() (any, error) { return map[string]int{"seeds": 30}, nil },
		"episodes": func() (any, error) { return nil, errors.New("load scenario \"x.json\"") },
	})
	for _, test := range []struct {
		name string
		code int
		body string
	}{
		{"rules", http.StatusOK, `{"seeds":30}`},
		{"episodes", http.StatusInternalServerError, `load scenario "x.json"`},
		{"autre", http.StatusNotFound, "404"},
	} {
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/study/"+test.name, nil))
		if response.Code != test.code || !strings.Contains(response.Body.String(), test.body) {
			t.Errorf("%s: status = %d, body = %q, want %d and %q", test.name, response.Code, response.Body.String(), test.code, test.body)
		}
	}
}

// TestTurnsCarryTheRealPriceOfTheirDate: each turn sent to the page carries its date and the real price of that day.
func TestTurnsCarryTheRealPriceOfTheirDate(t *testing.T) {
	server := NewWebServer("", fstest.MapFS{}, "", scenario.Scenario{}, nil, 1000)
	encode := func(turn int) string {
		data, err := json.Marshal(server.withRealPrice(output.TurnReport{Turn: turn}))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := encode(1); strings.Contains(got, "real") || strings.Contains(got, `"date"`) {
		t.Errorf("no real prices: %s", got)
	}

	server.SetRealPrices(func(scenario.Scenario) ([]string, []float64, error) {
		return []string{"2005-01-03", "2005-01-10"}, []float64{8.5, 0}, nil
	})
	server.real = server.loadRealPrices(scenario.Scenario{Name: "episode-test"})
	for turn, want := range map[int]string{1: `"date":"2005-01-03","realPrice":8.5}`, 2: `"date":"2005-01-10","realPrice":0}`} {
		if got := encode(turn); !strings.HasSuffix(got, want) {
			t.Errorf("turn %d = %s, want it to end with %s", turn, got, want)
		}
	}
	if got := encode(3); strings.Contains(got, "realPrice") {
		t.Errorf("after the last real price: %s", got)
	}

	server.SetRealPrices(func(scenario.Scenario) ([]string, []float64, error) { return nil, nil, errors.New("no file") })
	server.real = server.loadRealPrices(scenario.Scenario{Name: "episode-test"})
	if got := encode(1); !strings.Contains(got, `"realPriceError":"real price unavailable`) {
		t.Errorf("unreadable file: %s", got)
	}

	server.SetRealPrices(func(scenario.Scenario) ([]string, []float64, error) {
		return []string{"2005-01-03"}, []float64{8.5}, nil
	})
	server.real = server.loadRealPrices(scenario.Scenario{Name: "crisis-and-reform"})
	if got := encode(1); strings.Contains(got, "real") {
		t.Errorf("scenario not tuned on a real period: %s", got)
	}
}

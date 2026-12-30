package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"carbonmarket/scenario"
)

// TestLoadPresetsPutsStartingScenarioFirstOnce: the starting scenario comes first, once, then the others in alphabetical order; a broken file is named.
func TestLoadPresetsPutsStartingScenarioFirstOnce(t *testing.T) {
	start, err := scenario.LoadFromFile("scenario/episode-2024-2026-current-market.json")
	if err != nil {
		t.Fatal(err)
	}
	presets, err := loadPresets("scenario", start)
	if err != nil {
		t.Fatalf("loadPresets() error = %v", err)
	}
	var names []string
	for _, preset := range presets {
		names = append(names, preset.Name)
	}
	if want := []string{
		"episode-2024-2026-current-market", "crisis-and-reform",
		"episode-2006-over-allocation", "episode-2008-2013-crisis", "episode-2018-msr", "episode-2021-2023-rally",
		"geometric-cap", "no-regulation", "overly-strict-circuit-breaker", "speculative-bubble", "strong-regulation",
	}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{"name": ""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPresets(dir, start); err == nil || !strings.Contains(err.Error(), "broken.json") {
		t.Errorf("loadPresets(broken) error = %v, want an error naming broken.json", err)
	}
}

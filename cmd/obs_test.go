// Copyright (c) 2026 Derick Schaefer
// Licensed under the MIT License. See LICENSE file for details.

package cmd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/derickschaefer/reserve/internal/app"
	"github.com/derickschaefer/reserve/internal/config"
	"github.com/derickschaefer/reserve/internal/fred"
	"github.com/derickschaefer/reserve/internal/model"
	"github.com/derickschaefer/reserve/internal/render"
	"github.com/derickschaefer/reserve/internal/store"
	"github.com/spf13/cobra"
)

func TestLatestRowRoundTripPreservesNumericValue(t *testing.T) {
	src := &model.Observation{
		Date:     time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		Value:    4.25,
		ValueRaw: "4.25",
	}

	row := latestRowFromObservation("UNRATE", src)
	got := latestRowToSeriesData(row)
	if got == nil || len(got.Obs) != 1 {
		t.Fatalf("unexpected series data shape: %+v", got)
	}
	if got.SeriesID != "UNRATE" {
		t.Fatalf("series id mismatch: got %q", got.SeriesID)
	}
	if got.Obs[0].Value != 4.25 {
		t.Fatalf("numeric value mismatch: got %v want 4.25", got.Obs[0].Value)
	}
	if got.Obs[0].ValueRaw != "4.25" {
		t.Fatalf("raw value mismatch: got %q want %q", got.Obs[0].ValueRaw, "4.25")
	}
}

func TestLatestRowRoundTripPreservesNaN(t *testing.T) {
	src := &model.Observation{
		Date:     time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		Value:    math.NaN(),
		ValueRaw: ".",
	}
	row := latestRowFromObservation("GDP", src)
	got := latestRowToSeriesData(row)
	if got == nil || len(got.Obs) != 1 {
		t.Fatalf("unexpected series data shape: %+v", got)
	}
	if !math.IsNaN(got.Obs[0].Value) {
		t.Fatalf("expected NaN value, got %v", got.Obs[0].Value)
	}
	if got.Obs[0].ValueRaw != "." {
		t.Fatalf("raw value mismatch: got %q want .", got.Obs[0].ValueRaw)
	}
}

func TestLatestRowToSeriesDataPreservesCitationMeta(t *testing.T) {
	row := latestRow{
		SeriesID: "MORTGAGE30US",
		Date:     "2026-01-08",
		ValueNum: 6.16,
		Value:    "6.16",
		Meta: &model.SeriesMeta{
			ID:           "MORTGAGE30US",
			CitationText: "Source: Freddie Mac via FRED",
		},
	}
	got := latestRowToSeriesData(row)
	if got.Meta == nil {
		t.Fatalf("expected metadata to be preserved")
	}
	if got.Meta.CitationText != "Source: Freddie Mac via FRED" {
		t.Fatalf("citation text mismatch: got %q", got.Meta.CitationText)
	}
}

func TestObsFooterWriterUsesStderrForMachineFormats(t *testing.T) {
	cmd := &cobra.Command{}
	var outBuf bytes.Buffer
	var errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)

	if got := obsFooterWriter(cmd, render.FormatJSONL); got != cmd.ErrOrStderr() {
		t.Fatalf("jsonl footer writer should be stderr")
	}
	if got := obsFooterWriter(cmd, render.FormatJSON); got != cmd.ErrOrStderr() {
		t.Fatalf("json footer writer should be stderr")
	}
	if got := obsFooterWriter(cmd, render.FormatCSV); got != cmd.ErrOrStderr() {
		t.Fatalf("csv footer writer should be stderr")
	}
	if got := obsFooterWriter(cmd, render.FormatTable); got != cmd.OutOrStdout() {
		t.Fatalf("table footer writer should be stdout")
	}
}

func TestLatestCitationFooter(t *testing.T) {
	rows := []latestRow{
		{SeriesID: "UNRATE", Meta: &model.SeriesMeta{CitationText: "Source: Bureau of Labor Statistics via FRED"}},
		{SeriesID: "WFHFRACMATRETAIL", Meta: &model.SeriesMeta{CitationText: "Sources: Barrero, Jose Maria; Davis, Steven J.; Bloom, Nick via FRED"}},
		{SeriesID: "GDP", Meta: &model.SeriesMeta{CitationText: "Source: Bureau of Economic Analysis via FRED"}},
	}

	got := latestCitationFooter(rows)
	want := "Sources by series:\n- UNRATE: Bureau of Labor Statistics via FRED\n- WFHFRACMATRETAIL: Barrero, Jose Maria; Davis, Steven J.; Bloom, Nick via FRED\n- GDP: Bureau of Economic Analysis via FRED"
	if got != want {
		t.Fatalf("citation footer = %q, want %q", got, want)
	}
}

func TestLatestCitationFooterKeepsSingleSourceLabel(t *testing.T) {
	rows := []latestRow{
		{Meta: &model.SeriesMeta{CitationText: "Source: Bureau of Labor Statistics via FRED"}},
	}

	got := latestCitationFooter(rows)
	want := "Source: Bureau of Labor Statistics via FRED"
	if got != want {
		t.Fatalf("citation footer = %q, want %q", got, want)
	}
}

func TestObsCitationFooterMultiSource(t *testing.T) {
	series := []*model.SeriesData{
		{SeriesID: "FEDFUNDS", Meta: &model.SeriesMeta{CitationText: "Source: Board of Governors via FRED"}},
		{SeriesID: "UNRATE", Meta: &model.SeriesMeta{CitationText: "Source: Bureau of Labor Statistics via FRED"}},
		{SeriesID: "WFHCOVIDFRACMATMEN", Meta: &model.SeriesMeta{CitationText: "Sources: Barrero, Jose Maria; Davis, Steven J.; Bloom, Nick via FRED"}},
	}
	got := obsCitationFooter(series)
	want := "Sources by series:\n- FEDFUNDS: Board of Governors via FRED\n- UNRATE: Bureau of Labor Statistics via FRED\n- WFHCOVIDFRACMATMEN: Barrero, Jose Maria; Davis, Steven J.; Bloom, Nick via FRED"
	if got != want {
		t.Fatalf("obs citation footer = %q, want %q", got, want)
	}
}

func TestObsCitationFooterSingleSource(t *testing.T) {
	series := []*model.SeriesData{
		{Meta: &model.SeriesMeta{CitationText: "Source: Board of Governors via FRED"}},
	}
	got := obsCitationFooter(series)
	want := "Source: Board of Governors via FRED"
	if got != want {
		t.Fatalf("obs citation footer = %q, want %q", got, want)
	}
}

func TestResolveObsSourceDefaultIsLive(t *testing.T) {
	src, err := resolveObsSource("")
	if err != nil {
		t.Fatalf("resolveObsSource default: %v", err)
	}
	if src.name() != "live" {
		t.Fatalf("default source = %q, want live", src.name())
	}
}

func TestResolveObsSourceRejectsUnknown(t *testing.T) {
	if _, err := resolveObsSource("bogus"); err == nil {
		t.Fatalf("expected unknown source error")
	}
}

func TestResolveObsSourceRecognisesPlannedButUnconfiguredSources(t *testing.T) {
	if _, err := resolveObsSource("snowflake"); err == nil || err.Error() != "source 'snowflake' not configured" {
		t.Fatalf("unexpected snowflake resolution error: %v", err)
	}
	if _, err := resolveObsSource("bogus"); err == nil || err.Error() != "unknown source: bogus" {
		t.Fatalf("unexpected bogus resolution error: %v", err)
	}
}

func TestValidateObsSourceConfigSkipsAPIKeyForCache(t *testing.T) {
	deps := &app.Deps{Config: &config.Config{DBPath: "/tmp/reserve.db"}}
	src, err := resolveObsSource("cache")
	if err != nil {
		t.Fatalf("resolveObsSource(cache): %v", err)
	}
	if err := validateObsSourceConfig(deps, src); err != nil {
		t.Fatalf("cache source should not require API key: %v", err)
	}
}

func TestValidateObsSourceConfigRequiresAPIKeyForLive(t *testing.T) {
	deps := &app.Deps{Config: &config.Config{}}
	src, err := resolveObsSource("live")
	if err != nil {
		t.Fatalf("resolveObsSource(live): %v", err)
	}
	if err := validateObsSourceConfig(deps, src); err == nil {
		t.Fatalf("live source should require API key")
	}
}

func TestCacheObsSourceGetsStoredData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "reserve.db")
	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	data := model.SeriesData{
		SeriesID: "GDP",
		Obs: []model.Observation{{
			Date:     time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			Value:    100,
			ValueRaw: "100",
		}},
	}
	key := store.ObsKey("GDP", "2024-01-01", "2024-12-31", "", "", "")
	if err := s.PutObs(key, data); err != nil {
		t.Fatalf("PutObs: %v", err)
	}
	if err := s.PutSeriesMeta(model.SeriesMeta{
		ID:                "GDP",
		Title:             "Gross Domestic Product",
		CopyrightStatus:   "public_domain_citation_requested",
		CitationText:      "Source: Bureau of Economic Analysis via FRED",
		LastRightsCheckAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("PutSeriesMeta: %v", err)
	}

	deps := &app.Deps{
		Config: &config.Config{DBPath: dbPath},
		Store:  s,
	}

	src, err := resolveObsSource("cache")
	if err != nil {
		t.Fatalf("resolveObsSource(cache): %v", err)
	}
	got, cacheHit, warnings, err := src.get(t.Context(), deps, "GDP", fred.ObsOptions{
		Start: "2024-01-01",
		End:   "2024-12-31",
	})
	if err != nil {
		t.Fatalf("cache source get: %v", err)
	}
	if !cacheHit {
		t.Fatalf("expected cacheHit=true")
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", warnings)
	}
	if got == nil || got.SeriesID != "GDP" {
		t.Fatalf("unexpected series data: %+v", got)
	}
	if got.Meta == nil || got.Meta.Title != "Gross Domestic Product" {
		t.Fatalf("expected attached metadata, got %+v", got.Meta)
	}
	if len(got.Obs) != 1 || got.Obs[0].Value != 100 {
		t.Fatalf("unexpected observations: %+v", got.Obs)
	}
}

func TestCacheObsSourceWarnsAndSelectsCanonicalSet(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "reserve.db")
	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	shortKey := store.ObsKey("GDP", "2024-01-01", "", "", "", "")
	longKey := store.ObsKey("GDP", "2020-01-01", "", "", "", "")
	if err := s.PutObs(shortKey, model.SeriesData{
		SeriesID: "GDP",
		Obs: []model.Observation{
			{Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Value: 1, ValueRaw: "1"},
			{Date: time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC), Value: 2, ValueRaw: "2"},
		},
	}); err != nil {
		t.Fatalf("PutObs short: %v", err)
	}
	if err := s.PutObs(longKey, model.SeriesData{
		SeriesID: "GDP",
		Obs: []model.Observation{
			{Date: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), Value: 1, ValueRaw: "1"},
			{Date: time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC), Value: 2, ValueRaw: "2"},
			{Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Value: 3, ValueRaw: "3"},
		},
	}); err != nil {
		t.Fatalf("PutObs long: %v", err)
	}
	if err := s.PutSeriesMeta(model.SeriesMeta{
		ID:                "GDP",
		Title:             "Gross Domestic Product",
		CopyrightStatus:   "public_domain_citation_requested",
		CitationText:      "Source: Bureau of Economic Analysis via FRED",
		LastRightsCheckAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("PutSeriesMeta: %v", err)
	}

	deps := &app.Deps{
		Config: &config.Config{DBPath: dbPath},
		Store:  s,
	}

	src, err := resolveObsSource("cache")
	if err != nil {
		t.Fatalf("resolveObsSource(cache): %v", err)
	}
	got, cacheHit, warnings, err := src.get(t.Context(), deps, "GDP", fred.ObsOptions{})
	if err != nil {
		t.Fatalf("cache source get: %v", err)
	}
	if !cacheHit {
		t.Fatalf("expected cacheHit=true")
	}
	if got == nil || len(got.Obs) != 3 {
		t.Fatalf("expected canonical widest set, got %+v", got)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one warning, got %v", warnings)
	}
}

func TestCacheObsSourceFailsClosedWithoutRightsIndex(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "reserve.db")
	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	key := store.ObsKey("GDP", "2024-01-01", "2024-12-31", "", "", "")
	if err := s.PutObs(key, model.SeriesData{
		SeriesID: "GDP",
		Obs: []model.Observation{
			{Date: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), Value: 100, ValueRaw: "100"},
		},
	}); err != nil {
		t.Fatalf("PutObs: %v", err)
	}
	if err := s.PutSeriesMeta(model.SeriesMeta{ID: "GDP", Title: "Gross Domestic Product"}); err != nil {
		t.Fatalf("PutSeriesMeta: %v", err)
	}

	deps := &app.Deps{
		Config: &config.Config{DBPath: dbPath},
		Store:  s,
	}

	src, err := resolveObsSource("cache")
	if err != nil {
		t.Fatalf("resolveObsSource(cache): %v", err)
	}
	_, _, _, err = src.get(t.Context(), deps, "GDP", fred.ObsOptions{
		Start: "2024-01-01",
		End:   "2024-12-31",
	})
	if err == nil {
		t.Fatalf("expected compliance failure when rights index is missing")
	}
}

func TestWriteMultiSeriesTable_WritesToOutFile(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "table.txt")
	cmd := &cobra.Command{}
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)

	err := writeMultiSeriesTable(
		cmd,
		outPath,
		[]string{"SERIES", "DATE", "VALUE"},
		func(add func(...string)) {
			add("WALCL", "2026-12-16", "6749679")
			add("WTREGEN", "2026-12-16", "849676")
		},
		[]string{"partial warning"},
		"Source: Board of Governors via FRED",
	)
	if err != nil {
		t.Fatalf("writeMultiSeriesTable: %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out file: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, "WALCL") || !strings.Contains(content, "WTREGEN") {
		t.Fatalf("out file missing series rows:\n%s", content)
	}
	if !strings.Contains(content, "Source: Board of Governors via FRED") {
		t.Fatalf("out file missing citation footer:\n%s", content)
	}
	if outBuf.Len() != 0 {
		t.Fatalf("expected empty stdout when --out is set, got %q", outBuf.String())
	}
	if !strings.Contains(errBuf.String(), "partial warning") {
		t.Fatalf("expected warning on stderr when --out is set, got %q", errBuf.String())
	}
}

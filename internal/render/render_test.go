// Copyright (c) 2026 Derick Schaefer
// Licensed under the MIT License. See LICENSE file for details.

package render

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/derickschaefer/reserve/internal/model"
)

func TestRenderTable_CitationRequired_AppendsCitationFooter(t *testing.T) {
	result := &model.Result{
		Kind: model.KindSeriesData,
		Data: &model.SeriesData{
			SeriesID: "MORTGAGE30US",
			Meta: &model.SeriesMeta{
				ID:              "MORTGAGE30US",
				CopyrightStatus: "copyrighted_citation_required",
				CitationText:    "Source: Freddie Mac via FRED",
			},
			Obs: []model.Observation{
				{
					Date:     time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC),
					Value:    6.16,
					ValueRaw: "6.16",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := Render(&buf, result, FormatTable); err != nil {
		t.Fatalf("Render(table): %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "MORTGAGE30US") {
		t.Fatalf("table output missing series row: %s", out)
	}
	if !strings.Contains(out, "Source: Freddie Mac via FRED") {
		t.Fatalf("table output missing citation footer: %s", out)
	}
}

func TestRenderJSON_SeriesData_IncludesRightsFields(t *testing.T) {
	result := &model.Result{
		Kind: model.KindSeriesData,
		Data: &model.SeriesData{
			SeriesID: "FEDFUNDS",
			Meta: &model.SeriesMeta{
				ID:              "FEDFUNDS",
				CopyrightStatus: "public_domain_citation_requested",
				CitationText:    "Source: Board of Governors via FRED",
			},
			Obs: []model.Observation{
				{
					Date:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
					Value:    3.64,
					ValueRaw: "3.64",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := Render(&buf, result, FormatJSON); err != nil {
		t.Fatalf("Render(json): %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `"copyright_status": "public_domain_citation_requested"`) {
		t.Fatalf("json output missing copyright status: %s", out)
	}
	if !strings.Contains(out, `"citation_text": "Source: Board of Governors via FRED"`) {
		t.Fatalf("json output missing citation text: %s", out)
	}
}

func TestRenderJSON_SeriesData_NaNEncodesAsNull(t *testing.T) {
	result := &model.Result{
		Kind: model.KindSeriesData,
		Data: &model.SeriesData{
			SeriesID: "APU0000703113",
			Obs: []model.Observation{
				{
					Date:     time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
					Value:    math.NaN(),
					ValueRaw: ".",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := Render(&buf, result, FormatJSON); err != nil {
		t.Fatalf("Render(json): %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `"value": null`) {
		t.Fatalf("json output should encode NaN as null: %s", out)
	}
}

func TestRenderCSV_SeriesData_IncludesCitationColumn(t *testing.T) {
	result := &model.Result{
		Kind: model.KindSeriesData,
		Data: &model.SeriesData{
			SeriesID: "FEDFUNDS",
			Meta: &model.SeriesMeta{
				ID:              "FEDFUNDS",
				CopyrightStatus: "public_domain_citation_requested",
				CitationText:    "Source: Board of Governors via FRED",
			},
			Obs: []model.Observation{
				{
					Date:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
					Value:    3.64,
					ValueRaw: "3.64",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := Render(&buf, result, FormatCSV); err != nil {
		t.Fatalf("Render(csv): %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "citation_text") {
		t.Fatalf("csv output missing citation column: %s", out)
	}
	if !strings.Contains(out, "Source: Board of Governors via FRED") {
		t.Fatalf("csv output missing citation text: %s", out)
	}
}

func TestRenderRejectsUnknownFormat(t *testing.T) {
	result := &model.Result{Kind: model.KindSeriesMeta, Data: []model.SeriesMeta{}}

	var buf bytes.Buffer
	err := Render(&buf, result, "jsno")
	if err == nil {
		t.Fatalf("expected unknown format error")
	}
	if !strings.Contains(err.Error(), "unknown format") {
		t.Fatalf("expected unknown format error, got %v", err)
	}
}

func sampleMultiSeriesResults() []*model.Result {
	d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return []*model.Result{
		{
			Kind: model.KindSeriesData,
			Data: &model.SeriesData{
				SeriesID: "WALCL",
				Meta:     &model.SeriesMeta{ID: "WALCL", CitationText: "Source: Board via FRED"},
				Obs: []model.Observation{
					{Date: d, Value: 6750000, ValueRaw: "6750000"},
				},
			},
		},
		{
			Kind: model.KindSeriesData,
			Data: &model.SeriesData{
				SeriesID: "WTREGEN",
				Obs: []model.Observation{
					{Date: d, Value: math.NaN(), ValueRaw: "."},
					{Date: d.AddDate(0, 0, 7), Value: 850000, ValueRaw: "850000"},
				},
			},
		},
	}
}

func TestRenderAllTo_JSONL_PreservesAllSeries(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "obs.jsonl")
	if err := RenderAllTo(outPath, sampleMultiSeriesResults(), FormatJSONL); err != nil {
		t.Fatalf("RenderAllTo(jsonl): %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 jsonl lines, got %d:\n%s", len(lines), string(raw))
	}
	if !strings.Contains(lines[0], `"series_id":"WALCL"`) {
		t.Fatalf("missing WALCL row: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"series_id":"WTREGEN"`) {
		t.Fatalf("missing WTREGEN row: %s", lines[1])
	}
}

func TestRenderAllTo_CSV_SingleHeaderAllRows(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "obs.csv")
	if err := RenderAllTo(outPath, sampleMultiSeriesResults(), FormatCSV); err != nil {
		t.Fatalf("RenderAllTo(csv): %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected 1 header + 3 rows, got %d:\n%s", len(rows), string(raw))
	}
	if rows[0][0] != "series_id" || rows[1][0] != "WALCL" || rows[2][0] != "WTREGEN" {
		t.Fatalf("unexpected csv rows: %+v", rows)
	}
}

func TestRenderAllTo_JSON_ValidArrayWithNaNAsNull(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "obs.json")
	if err := RenderAllTo(outPath, sampleMultiSeriesResults(), FormatJSON); err != nil {
		t.Fatalf("RenderAllTo(json): %v", err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("invalid json array: %v\n%s", err, string(raw))
	}
	if len(decoded) != 2 {
		t.Fatalf("expected 2 results in json array, got %d", len(decoded))
	}
	if !strings.Contains(string(raw), `"value": null`) {
		t.Fatalf("expected NaN encoded as null:\n%s", string(raw))
	}
}

// Copyright (c) 2026 Derick Schaefer
// Licensed under the MIT License. See LICENSE file for details.

// Package render converts Result values into human-readable or machine-parseable
// output. Each format is a separate function; the top-level Render dispatcher
// selects based on the format string.
package render

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/derickschaefer/reserve/internal/model"
	"github.com/olekukonko/tablewriter"
)

// Format constants matching --format flag values.
const (
	FormatTable = "table"
	FormatJSON  = "json"
	FormatJSONL = "jsonl"
	FormatCSV   = "csv"
	FormatTSV   = "tsv"
	FormatMD    = "md"
)

// Render writes result to w in the specified format.
func Render(w io.Writer, result *model.Result, format string) error {
	switch format {
	case FormatJSON:
		return renderJSON(w, result)
	case FormatJSONL:
		return renderJSONL(w, result)
	case FormatCSV:
		return renderDelimited(w, result, ',')
	case FormatTSV:
		return renderDelimited(w, result, '\t')
	case FormatMD:
		return renderMarkdown(w, result)
	case FormatTable, "":
		return renderTable(w, result)
	default:
		return fmt.Errorf("unknown format %q: choose table|json|jsonl|csv|tsv|md", format)
	}
}

// RenderTo writes to stdout by default; if path is non-empty, writes to file.
func RenderTo(path string, result *model.Result, format string) error {
	if path == "" {
		return Render(os.Stdout, result, format)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	if err := Render(f, result, format); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func RenderAll(w io.Writer, results []*model.Result, format string) error {
	if len(results) == 0 {
		return nil
	}
	if len(results) == 1 {
		return Render(w, results[0], format)
	}
	switch format {
	case FormatJSON:
		return renderJSONAll(w, results)
	case FormatJSONL:
		for _, r := range results {
			if err := renderJSONL(w, r); err != nil {
				return err
			}
		}
		return nil
	case FormatCSV:
		return renderDelimitedAll(w, results, ',')
	case FormatTSV:
		return renderDelimitedAll(w, results, '\t')
	case FormatMD, FormatTable, "":
		for _, r := range results {
			if err := Render(w, r, format); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown format %q: choose table|json|jsonl|csv|tsv|md", format)
	}
}

func RenderAllTo(path string, results []*model.Result, format string) error {
	if path == "" {
		return RenderAll(os.Stdout, results, format)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	if err := RenderAll(f, results, format); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// ─── JSON ─────────────────────────────────────────────────────────────────────

func sanitizeJSONResult(result *model.Result) any {
	if result == nil || result.Kind != model.KindSeriesData {
		return result
	}
	sd, ok := result.Data.(*model.SeriesData)
	if !ok {
		return result
	}
	type jsonObservation struct {
		Date          time.Time `json:"date"`
		Value         any       `json:"value"`
		ValueRaw      string    `json:"value_raw"`
		RealtimeStart string    `json:"realtime_start,omitempty"`
		RealtimeEnd   string    `json:"realtime_end,omitempty"`
	}
	type jsonSeriesData struct {
		SeriesID string            `json:"series_id"`
		Meta     *model.SeriesMeta `json:"meta,omitempty"`
		Obs      []jsonObservation `json:"observations"`
	}
	obs := make([]jsonObservation, 0, len(sd.Obs))
	for _, o := range sd.Obs {
		var v any = o.Value
		if math.IsNaN(o.Value) {
			v = nil
		}
		obs = append(obs, jsonObservation{
			Date:          o.Date,
			Value:         v,
			ValueRaw:      o.ValueRaw,
			RealtimeStart: o.RealtimeStart,
			RealtimeEnd:   o.RealtimeEnd,
		})
	}
	sanitized := *result
	sanitized.Data = jsonSeriesData{
		SeriesID: sd.SeriesID,
		Meta:     sd.Meta,
		Obs:      obs,
	}
	return sanitized
}

func renderJSON(w io.Writer, result *model.Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(sanitizeJSONResult(result))
}

func renderJSONAll(w io.Writer, results []*model.Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	items := make([]any, len(results))
	for i, r := range results {
		items[i] = sanitizeJSONResult(r)
	}
	return enc.Encode(items)
}

// ─── JSONL ────────────────────────────────────────────────────────────────────

// jsonlRow is a canonical JSONL record for time series observations.
type jsonlRow struct {
	SeriesID     string      `json:"series_id"`
	Date         string      `json:"date"`
	Value        interface{} `json:"value"` // float64 or null
	ValueRaw     string      `json:"value_raw"`
	CitationText string      `json:"citation_text,omitempty"`
}

func renderJSONL(w io.Writer, result *model.Result) error {
	enc := json.NewEncoder(w)
	switch result.Kind {
	case model.KindSeriesData:
		sd, ok := result.Data.(*model.SeriesData)
		if !ok {
			return renderJSON(w, result)
		}
		for _, obs := range sd.Obs {
			row := jsonlRow{
				SeriesID: sd.SeriesID,
				Date:     obs.Date.Format("2006-01-02"),
				ValueRaw: obs.ValueRaw,
			}
			if sd.Meta != nil {
				row.CitationText = sd.Meta.CitationText
			}
			if math.IsNaN(obs.Value) {
				row.Value = nil
			} else {
				row.Value = obs.Value
			}
			if err := enc.Encode(row); err != nil {
				return err
			}
		}
		return nil
	case model.KindSeriesMeta:
		return enc.Encode(result.Data)
	default:
		return enc.Encode(result.Data)
	}
}

// ─── Table ────────────────────────────────────────────────────────────────────

func renderTable(w io.Writer, result *model.Result) error {
	switch result.Kind {
	case model.KindSeriesData:
		sd, ok := result.Data.(*model.SeriesData)
		if !ok {
			return fmt.Errorf("unexpected data type for series_data")
		}
		return renderObsTable(w, sd)
	case model.KindSeriesMeta:
		meta, ok := result.Data.(*model.SeriesMeta)
		if !ok {
			// could be a slice
			if metas, ok2 := result.Data.([]model.SeriesMeta); ok2 {
				return renderSeriesMetaSliceTable(w, metas)
			}
			return fmt.Errorf("unexpected data type for series_meta")
		}
		return renderSeriesMetaTable(w, meta)
	case model.KindSearchResult:
		sr, ok := result.Data.(*model.SearchResult)
		if !ok {
			return fmt.Errorf("unexpected data type for search_result")
		}
		return renderSearchTable(w, sr)
	default:
		// Fallback: JSON
		return renderJSON(w, result)
	}
}

func renderObsTable(w io.Writer, sd *model.SeriesData) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"SERIES", "DATE", "VALUE"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetColumnAlignment([]int{
		tablewriter.ALIGN_LEFT,
		tablewriter.ALIGN_LEFT,
		tablewriter.ALIGN_RIGHT,
	})
	tw.SetAutoWrapText(false)

	for _, obs := range sd.Obs {
		val := formatValue(obs.Value)
		tw.Append([]string{
			sd.SeriesID,
			obs.Date.Format("2006-01-02"),
			val,
		})
	}
	tw.Render()
	printCitationFooter(w, sd.Meta)
	return nil
}

func renderSeriesMetaTable(w io.Writer, m *model.SeriesMeta) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"FIELD", "VALUE"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetColWidth(80)
	tw.SetAutoWrapText(true)

	rows := [][]string{
		{"ID", m.ID},
		{"Title", m.Title},
		{"Copyright Status", m.CopyrightStatus},
		{"Frequency", m.Frequency},
		{"Units", m.Units},
		{"Seasonal Adj.", m.SeasonalAdjustment},
		{"Observation Start", m.ObservationStart},
		{"Observation End", m.ObservationEnd},
		{"Last Updated", m.LastUpdated},
		{"Popularity", fmt.Sprintf("%d", m.Popularity)},
	}
	if m.Notes != "" {
		notes := m.Notes
		if len(notes) > 200 {
			notes = notes[:200] + "…"
		}
		rows = append(rows, []string{"Notes", notes})
	}
	for _, r := range rows {
		tw.Append(r)
	}
	tw.Render()
	printCitationFooter(w, m)
	return nil
}

func renderSeriesMetaSliceTable(w io.Writer, metas []model.SeriesMeta) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"ID", "TITLE", "FREQ", "UNITS", "LAST UPDATED"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAutoWrapText(false)
	tw.SetColWidth(40)

	for _, m := range metas {
		title := m.Title
		if len(title) > 50 {
			title = title[:47] + "..."
		}
		units := m.UnitsShort
		if units == "" {
			units = m.Units
		}
		if len(units) > 20 {
			units = units[:17] + "..."
		}
		tw.Append([]string{
			m.ID,
			title,
			m.FrequencyShort,
			units,
			m.LastUpdated,
		})
	}
	tw.Render()
	return nil
}

func renderSearchTable(w io.Writer, sr *model.SearchResult) error {
	fmt.Fprintf(w, "Search results for: %q\n\n", sr.Query)
	return renderSeriesMetaSliceTable(w, sr.Series)
}

// ─── CSV / TSV ────────────────────────────────────────────────────────────────

func renderDelimited(w io.Writer, result *model.Result, sep rune) error {
	cw := csv.NewWriter(w)
	cw.Comma = sep

	switch result.Kind {
	case model.KindSeriesData:
		sd, ok := result.Data.(*model.SeriesData)
		if !ok {
			return fmt.Errorf("unexpected data type for series_data")
		}
		header := []string{"series_id", "date", "value", "value_raw"}
		includeCitation := sd.Meta != nil && sd.Meta.CitationText != ""
		if includeCitation {
			header = append(header, "citation_text")
		}
		_ = cw.Write(header)
		for _, obs := range sd.Obs {
			row := []string{
				sd.SeriesID,
				obs.Date.Format("2006-01-02"),
				formatValue(obs.Value),
				obs.ValueRaw,
			}
			if includeCitation {
				row = append(row, sd.Meta.CitationText)
			}
			_ = cw.Write(row)
		}
	case model.KindSeriesMeta:
		if metas, ok := result.Data.([]model.SeriesMeta); ok {
			_ = cw.Write([]string{"id", "title", "frequency", "units", "seasonal_adjustment", "observation_start", "observation_end", "last_updated", "popularity"})
			for _, m := range metas {
				_ = cw.Write([]string{
					m.ID, m.Title, m.Frequency, m.Units,
					m.SeasonalAdjustment, m.ObservationStart, m.ObservationEnd,
					m.LastUpdated, fmt.Sprintf("%d", m.Popularity),
				})
			}
		} else if meta, ok := result.Data.(*model.SeriesMeta); ok {
			_ = cw.Write([]string{"field", "value"})
			_ = cw.Write([]string{"id", meta.ID})
			_ = cw.Write([]string{"title", meta.Title})
			_ = cw.Write([]string{"copyright_status", meta.CopyrightStatus})
			_ = cw.Write([]string{"frequency", meta.Frequency})
			_ = cw.Write([]string{"units", meta.Units})
			if meta.CitationText != "" {
				_ = cw.Write([]string{"citation_text", meta.CitationText})
			}
		}
	default:
		// Fallback: serialize as JSON on a single line
		b, _ := json.Marshal(result.Data)
		_ = cw.Write([]string{string(b)})
	}

	cw.Flush()
	return cw.Error()
}

func renderDelimitedAll(w io.Writer, results []*model.Result, sep rune) error {
	seriesList := make([]*model.SeriesData, 0, len(results))
	includeCitation := false
	for _, r := range results {
		if r == nil || r.Kind != model.KindSeriesData {
			for _, item := range results {
				if err := renderDelimited(w, item, sep); err != nil {
					return err
				}
			}
			return nil
		}
		sd, ok := r.Data.(*model.SeriesData)
		if !ok {
			return fmt.Errorf("unexpected data type for series_data")
		}
		if sd.Meta != nil && sd.Meta.CitationText != "" {
			includeCitation = true
		}
		seriesList = append(seriesList, sd)
	}

	cw := csv.NewWriter(w)
	cw.Comma = sep
	header := []string{"series_id", "date", "value", "value_raw"}
	if includeCitation {
		header = append(header, "citation_text")
	}
	_ = cw.Write(header)
	for _, sd := range seriesList {
		citation := ""
		if sd.Meta != nil {
			citation = sd.Meta.CitationText
		}
		for _, obs := range sd.Obs {
			row := []string{
				sd.SeriesID,
				obs.Date.Format("2006-01-02"),
				formatValue(obs.Value),
				obs.ValueRaw,
			}
			if includeCitation {
				row = append(row, citation)
			}
			_ = cw.Write(row)
		}
	}
	cw.Flush()
	return cw.Error()
}

// ─── Markdown ─────────────────────────────────────────────────────────────────

func renderMarkdown(w io.Writer, result *model.Result) error {
	switch result.Kind {
	case model.KindSeriesData:
		sd, ok := result.Data.(*model.SeriesData)
		if !ok {
			return renderJSON(w, result)
		}
		fmt.Fprintf(w, "| SERIES | DATE | VALUE |\n|--------|------|-------|\n")
		for _, obs := range sd.Obs {
			fmt.Fprintf(w, "| %s | %s | %s |\n",
				sd.SeriesID,
				obs.Date.Format("2006-01-02"),
				formatValue(obs.Value),
			)
		}
		printCitationFooter(w, sd.Meta)
		return nil
	case model.KindSeriesMeta:
		if metas, ok := result.Data.([]model.SeriesMeta); ok {
			fmt.Fprintf(w, "| ID | TITLE | FREQ | UNITS | LAST UPDATED |\n|----|----|----|----|----|\n")
			for _, m := range metas {
				title := m.Title
				if len(title) > 50 {
					title = title[:47] + "..."
				}
				fmt.Fprintf(w, "| %s | %s | %s | %s | %s |\n",
					m.ID, mdEscape(title), m.FrequencyShort, m.UnitsShort, m.LastUpdated)
			}
		}
		return nil
	default:
		return renderJSON(w, result)
	}
}

func printCitationFooter(w io.Writer, meta *model.SeriesMeta) {
	if meta == nil || meta.CitationText == "" {
		return
	}
	fmt.Fprintf(w, "\n%s\n", meta.CitationText)
}

// ─── Warnings / Stats Footer ─────────────────────────────────────────────────

// PrintFooter writes warnings and stats to w when verbose mode is on.
func PrintFooter(w io.Writer, result *model.Result, verbose bool) {
	for _, warn := range result.Warnings {
		fmt.Fprintf(w, "⚠  %s\n", warn)
	}
	if verbose {
		src := "live"
		if result.Stats.CacheHit {
			src = "cache"
		}
		fmt.Fprintf(w, "\n[%s • %d items • %dms • %s]\n",
			result.GeneratedAt.Format(time.RFC3339),
			result.Stats.Items,
			result.Stats.DurationMs,
			src,
		)
	}
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

// formatValue formats an observation value for display.
// Always shows at least one decimal place (e.g. 4.0, not 4).
// Trims unnecessary trailing zeros beyond the first (e.g. 3.400000 → 3.4).
// Missing values (NaN) render as ".".
func formatValue(v float64) string {
	if math.IsNaN(v) {
		return "."
	}
	// Trim trailing zeros but keep at least one digit after the decimal point.
	s := strings.TrimRight(fmt.Sprintf("%.6f", v), "0")
	if strings.HasSuffix(s, ".") {
		s += "0" // "4." → "4.0"
	}
	return s
}

func mdEscape(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// ─── Additional Kind Renderers ────────────────────────────────────────────────

// renderReleasesTable renders a slice of Release as a table.
func renderReleasesTable(w io.Writer, releases []model.Release) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"ID", "NAME", "PRESS RELEASE", "LINK"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAutoWrapText(false)
	tw.SetColWidth(50)

	for _, r := range releases {
		pr := "No"
		if r.PressRelease {
			pr = "Yes"
		}
		link := r.Link
		if len(link) > 45 {
			link = link[:42] + "..."
		}
		tw.Append([]string{fmt.Sprintf("%d", r.ID), r.Name, pr, link})
	}
	tw.Render()
	return nil
}

// renderSourcesTable renders a slice of Source as a table.
func renderSourcesTable(w io.Writer, sources []model.Source) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"ID", "NAME", "LINK"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAutoWrapText(false)

	for _, s := range sources {
		link := s.Link
		if len(link) > 50 {
			link = link[:47] + "..."
		}
		tw.Append([]string{fmt.Sprintf("%d", s.ID), s.Name, link})
	}
	tw.Render()
	return nil
}

// renderCategoriesTable renders a slice of Category as a table.
func renderCategoriesTable(w io.Writer, cats []model.Category) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"ID", "NAME", "PARENT ID"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAutoWrapText(false)

	for _, c := range cats {
		tw.Append([]string{fmt.Sprintf("%d", c.ID), c.Name, fmt.Sprintf("%d", c.ParentID)})
	}
	tw.Render()
	return nil
}

// renderTagsTable renders a slice of Tag as a table.
func renderTagsTable(w io.Writer, tags []model.Tag) error {
	tw := tablewriter.NewWriter(w)
	tw.SetHeader([]string{"NAME", "GROUP", "POPULARITY", "SERIES COUNT"})
	tw.SetBorder(true)
	tw.SetRowLine(false)
	tw.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAlignment(tablewriter.ALIGN_LEFT)
	tw.SetAutoWrapText(false)

	for _, t := range tags {
		tw.Append([]string{t.Name, t.GroupID, fmt.Sprintf("%d", t.Popularity), fmt.Sprintf("%d", t.SeriesCount)})
	}
	tw.Render()
	return nil
}

// RenderReleases writes a release slice using the given format.
func RenderReleases(w io.Writer, releases []model.Release, format string) error {
	switch format {
	case FormatJSON, FormatJSONL:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(releases)
	case FormatCSV, FormatTSV:
		sep := ','
		if format == FormatTSV {
			sep = '\t'
		}
		cw := csv.NewWriter(w)
		cw.Comma = rune(sep)
		_ = cw.Write([]string{"id", "name", "press_release", "link"})
		for _, r := range releases {
			_ = cw.Write([]string{fmt.Sprintf("%d", r.ID), r.Name, fmt.Sprintf("%v", r.PressRelease), r.Link})
		}
		cw.Flush()
		return cw.Error()
	default:
		return renderReleasesTable(w, releases)
	}
}

// RenderSources writes a source slice using the given format.
func RenderSources(w io.Writer, sources []model.Source, format string) error {
	switch format {
	case FormatJSON, FormatJSONL:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(sources)
	case FormatCSV, FormatTSV:
		sep := ','
		if format == FormatTSV {
			sep = '\t'
		}
		cw := csv.NewWriter(w)
		cw.Comma = rune(sep)
		_ = cw.Write([]string{"id", "name", "link"})
		for _, s := range sources {
			_ = cw.Write([]string{fmt.Sprintf("%d", s.ID), s.Name, s.Link})
		}
		cw.Flush()
		return cw.Error()
	default:
		return renderSourcesTable(w, sources)
	}
}

// RenderCategories writes a category slice using the given format.
func RenderCategories(w io.Writer, cats []model.Category, format string) error {
	switch format {
	case FormatJSON, FormatJSONL:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(cats)
	default:
		return renderCategoriesTable(w, cats)
	}
}

// RenderTags writes a tag slice using the given format.
func RenderTags(w io.Writer, tags []model.Tag, format string) error {
	switch format {
	case FormatJSON, FormatJSONL:
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(tags)
	case FormatCSV, FormatTSV:
		sep := ','
		if format == FormatTSV {
			sep = '\t'
		}
		cw := csv.NewWriter(w)
		cw.Comma = rune(sep)
		_ = cw.Write([]string{"name", "group_id", "popularity", "series_count"})
		for _, t := range tags {
			_ = cw.Write([]string{t.Name, t.GroupID, fmt.Sprintf("%d", t.Popularity), fmt.Sprintf("%d", t.SeriesCount)})
		}
		cw.Flush()
		return cw.Error()
	default:
		return renderTagsTable(w, tags)
	}
}

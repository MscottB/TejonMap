package app

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/scanner"
)

const (
	queryExportEventName       = "query_export:progress"
	queryExportProgressEvery   = int64(500)
	queryExportProgressMinWait = 250 * time.Millisecond
)

type exportFormatSpec struct {
	norm       string
	ext        string
	filterName string
	filterPat  string
}

func resolveQueryExportFormat(raw string) (exportFormatSpec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "csv":
		return exportFormatSpec{norm: "csv", ext: "csv", filterName: "CSV Files (*.csv)", filterPat: "*.csv"}, nil
	case "json":
		return exportFormatSpec{norm: "json", ext: "json", filterName: "JSON Files (*.json)", filterPat: "*.json"}, nil
	case "md", "markdown":
		return exportFormatSpec{norm: "md", ext: "md", filterName: "Markdown Files (*.md)", filterPat: "*.md"}, nil
	default:
		return exportFormatSpec{}, fmt.Errorf("invalid format %q", raw)
	}
}

type selectedColIdx struct {
	idx  int
	name string
}

func resolveExportColumns(allCols, requested []string) ([]selectedColIdx, error) {
	if len(requested) == 0 {
		out := make([]selectedColIdx, len(allCols))
		for i, c := range allCols {
			out[i] = selectedColIdx{idx: i, name: c}
		}
		return out, nil
	}
	wanted := make(map[string]struct{}, len(requested))
	for _, c := range requested {
		wanted[c] = struct{}{}
	}
	out := make([]selectedColIdx, 0, len(requested))
	for i, c := range allCols {
		if _, ok := wanted[c]; ok {
			out = append(out, selectedColIdx{idx: i, name: c})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no selected columns matched the query result columns")
	}
	return out, nil
}

// CancelQueryExport cancels an active streaming query export (or all active exports if exportID is empty).
func (s *Service) CancelQueryExport(exportID string) error {
	id := strings.TrimSpace(exportID)
	s.mu.Lock()
	var cancels []context.CancelFunc
	if id == "" {
		for _, fn := range s.activeQueryExports {
			if fn != nil {
				cancels = append(cancels, fn)
			}
		}
	} else if fn, ok := s.activeQueryExports[id]; ok && fn != nil {
		cancels = append(cancels, fn)
	}
	s.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
	return nil
}

// ExportReadOnlyQueryToFile executes a read-only query in streaming mode and writes all rows
// for selected columns directly to a user-chosen CSV, JSON, or Markdown file without truncating at 500 rows.
func (s *Service) ExportReadOnlyQueryToFile(req ExportReadOnlyQueryRequest) (ExportReadOnlyQueryResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return ExportReadOnlyQueryResult{}, err
	}
	srvID := strings.TrimSpace(req.ServerID)
	if srvID == "" {
		return ExportReadOnlyQueryResult{}, errors.New("server_id is required")
	}
	spec, fmtErr := resolveQueryExportFormat(req.Format)
	if fmtErr != nil {
		return ExportReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.invalid_export_format", req.Format))
	}

	ctx := s.baseContext()
	srv, err := s.store.GetServer(ctx, srvID)
	if err != nil {
		return ExportReadOnlyQueryResult{}, fmt.Errorf("load server: %w", err)
	}
	if err := scanner.ValidateReadOnlyQueryForEngine(srv.Engine, req.SQLText); err != nil {
		return ExportReadOnlyQueryResult{}, fmt.Errorf("%s (%w)", msg(s.currentLocale(), "query.blocked_write"), err)
	}

	eng, ok := s.registry.Get(srv.Engine)
	if !ok {
		return ExportReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.unsupported_engine", string(srv.Engine)))
	}
	streamer, ok := eng.(scanner.ReadOnlyQueryStreamer)
	if !ok {
		return ExportReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.unsupported_engine", string(srv.Engine)))
	}

	pw, err := s.resolveServerPassword(srv, req.EphemeralPassword)
	if err != nil {
		return ExportReadOnlyQueryResult{}, err
	}

	defName := strings.TrimSpace(req.DefaultFilename)
	if defName == "" {
		defName = "tejonmap-consulta." + spec.ext
	}
	chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
		Title:           msg(s.currentLocale(), "dialog.export_file_title"),
		DefaultFilename: defName,
		Filters:         []runtime.FileFilter{{DisplayName: spec.filterName, Pattern: spec.filterPat}},
	})
	if err != nil {
		return ExportReadOnlyQueryResult{}, err
	}
	targetPath := strings.TrimSpace(chosen)
	if targetPath == "" {
		return ExportReadOnlyQueryResult{}, nil
	}
	targetPath = filepath.Clean(targetPath)

	exportID := strings.TrimSpace(req.ExportID)
	if exportID == "" {
		exportID = uuid.NewString()
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(targetPath), ".tejonmap-export-*")
	if err != nil {
		return ExportReadOnlyQueryResult{}, fmt.Errorf("create temp export file: %w", err)
	}
	tmpPath := tmpFile.Name()
	keepTemp := false
	defer func() {
		if tmpFile != nil {
			_ = tmpFile.Close()
		}
		if !keepTemp {
			_ = os.Remove(tmpPath)
		}
	}()

	exportCtx, cancel := context.WithTimeout(ctx, scanner.DefaultStreamExportTimeout)
	defer cancel()

	s.mu.Lock()
	if s.activeQueryExports == nil {
		s.activeQueryExports = make(map[string]context.CancelFunc)
	}
	s.activeQueryExports[exportID] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.activeQueryExports, exportID)
		s.mu.Unlock()
	}()

	bw := bufio.NewWriterSize(tmpFile, 64*1024)
	sink := &streamFileSink{
		spec:     spec,
		bw:       bw,
		exportID: exportID,
		emit:     s.emitEvent,
	}

	start := time.Now()
	cfg := scanner.ServerConfigFromRecord(srv, pw, scanner.DefaultAdHocQueryTimeout)
	dbUsed, rowCount, streamErr := streamer.StreamReadOnlyQuery(
		exportCtx,
		cfg,
		strings.TrimSpace(req.DatabaseName),
		req.SQLText,
		func(cols []string) error {
			return sink.initColumns(cols, req.SelectedColumns)
		},
		sink.writeRow,
	)

	if streamErr == nil {
		streamErr = sink.finish(rowCount)
	}
	if streamErr != nil {
		s.emitEvent(queryExportEventName, QueryExportProgressEvent{ExportID: exportID, RowCount: rowCount, Done: true})
		if errors.Is(streamErr, context.Canceled) {
			return ExportReadOnlyQueryResult{
				ExportID:  exportID,
				Format:    spec.norm,
				RowCount:  rowCount,
				Database:  dbUsed,
				Cancelled: true,
			}, nil
		}
		return ExportReadOnlyQueryResult{}, errors.New(scanner.SanitizeSecrets(streamErr.Error()))
	}

	if err := tmpFile.Close(); err != nil {
		return ExportReadOnlyQueryResult{}, fmt.Errorf("close export file: %w", err)
	}
	tmpFile = nil
	_ = os.Remove(targetPath)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return ExportReadOnlyQueryResult{}, fmt.Errorf("finalize export file: %w", err)
	}
	keepTemp = true

	s.emitEvent(queryExportEventName, QueryExportProgressEvent{ExportID: exportID, RowCount: rowCount, Done: true})
	return ExportReadOnlyQueryResult{
		ExportID:   exportID,
		FilePath:   targetPath,
		Format:     spec.norm,
		RowCount:   rowCount,
		DurationMS: time.Since(start).Milliseconds(),
		Database:   dbUsed,
	}, nil
}

type streamFileSink struct {
	spec     exportFormatSpec
	bw       *bufio.Writer
	csvW     *csv.Writer
	cols     []selectedColIdx
	exportID string
	emit     func(name string, data ...any)
	rows     int64
	lastEmit time.Time
}

func (s *streamFileSink) initColumns(allCols, requested []string) error {
	cols, err := resolveExportColumns(allCols, requested)
	if err != nil {
		return err
	}
	s.cols = cols
	switch s.spec.norm {
	case "csv":
		s.csvW = csv.NewWriter(s.bw)
		s.csvW.UseCRLF = true
		hdr := make([]string, len(cols))
		for i, c := range cols {
			hdr[i] = c.name
		}
		return s.csvW.Write(hdr)
	case "json":
		_, err := s.bw.WriteString("[")
		return err
	case "md":
		hdr := make([]string, len(cols))
		sep := make([]string, len(cols))
		for i, c := range cols {
			hdr[i] = escapeMDCell(c.name)
			sep[i] = "---"
		}
		_, err := fmt.Fprintf(s.bw, "| %s |\n| %s |", strings.Join(hdr, " | "), strings.Join(sep, " | "))
		return err
	default:
		return nil
	}
}

func (s *streamFileSink) writeRow(row []any) error {
	switch s.spec.norm {
	case "csv":
		rec := make([]string, len(s.cols))
		for i, c := range s.cols {
			if c.idx < len(row) {
				rec[i] = formatCellText(row[c.idx])
			}
		}
		if err := s.csvW.Write(rec); err != nil {
			return err
		}
	case "json":
		if s.rows == 0 {
			if _, err := s.bw.WriteString("\n  {"); err != nil {
				return err
			}
		} else {
			if _, err := s.bw.WriteString(",\n  {"); err != nil {
				return err
			}
		}
		for i, c := range s.cols {
			if i > 0 {
				if err := s.bw.WriteByte(','); err != nil {
					return err
				}
			}
			keyJSON, err := json.Marshal(c.name)
			if err != nil {
				return err
			}
			var val any
			if c.idx < len(row) {
				val = row[c.idx]
			}
			valJSON, err := json.Marshal(val)
			if err != nil {
				return err
			}
			if _, err := s.bw.Write(keyJSON); err != nil {
				return err
			}
			if err := s.bw.WriteByte(':'); err != nil {
				return err
			}
			if _, err := s.bw.Write(valJSON); err != nil {
				return err
			}
		}
		if err := s.bw.WriteByte('}'); err != nil {
			return err
		}
	case "md":
		cells := make([]string, len(s.cols))
		for i, c := range s.cols {
			if c.idx < len(row) {
				cells[i] = escapeMDCell(formatCellText(row[c.idx]))
			}
		}
		if _, err := fmt.Fprintf(s.bw, "\n| %s |", strings.Join(cells, " | ")); err != nil {
			return err
		}
	}

	s.rows++
	if s.rows%queryExportProgressEvery == 0 && time.Since(s.lastEmit) >= queryExportProgressMinWait {
		s.lastEmit = time.Now()
		s.emit(queryExportEventName, QueryExportProgressEvent{ExportID: s.exportID, RowCount: s.rows, Done: false})
	}
	return nil
}

func (s *streamFileSink) finish(rowCount int64) error {
	if s.spec.norm == "csv" && s.csvW != nil {
		s.csvW.Flush()
		if err := s.csvW.Error(); err != nil {
			return err
		}
	} else if s.spec.norm == "json" {
		suffix := "]\n"
		if rowCount > 0 {
			suffix = "\n]\n"
		}
		if _, err := s.bw.WriteString(suffix); err != nil {
			return err
		}
	} else if s.spec.norm == "md" {
		if _, err := s.bw.WriteString("\n"); err != nil {
			return err
		}
	}
	return s.bw.Flush()
}

func formatCellText(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func escapeMDCell(raw string) string {
	s := strings.ReplaceAll(raw, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

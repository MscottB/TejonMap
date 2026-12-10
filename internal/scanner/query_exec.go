package scanner

import (
	"context"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DefaultMaxQueryRows        = 500
	MaxAllowedQueryRows        = 10000
	MaxQueryCellBytes          = 64 * 1024
	cellTruncatedSuffix        = "... [truncated]"
	maxSafeJSInteger           = int64(1<<53) - 1
	DefaultAdHocQueryTimeout   = 20 * time.Second
	MaxAdHocQueryTimeout       = 30 * time.Second
	DefaultStreamExportTimeout = 5 * time.Minute
	MaxStreamExportTimeout     = 10 * time.Minute
)

// ReadOnlyQueryResult holds bounded read-only rows returned from a live database query.
type ReadOnlyQueryResult struct {
	Columns     []string `json:"columns"`
	ColumnTypes []string `json:"column_types,omitempty"`
	Rows        [][]any  `json:"rows"`
	RowCount    int      `json:"row_count"`
	Truncated   bool     `json:"truncated"`
	MaxRows     int      `json:"max_rows"`
	DurationMS  int64    `json:"duration_ms"`
	Database    string   `json:"database"`
}

// ReadOnlyQueryExecutor is implemented by engine scanners that support ad-hoc read-only queries.
type ReadOnlyQueryExecutor interface {
	ExecuteReadOnlyQuery(ctx context.Context, cfg ServerConfig, dbName, sqlText string, maxRows int) (ReadOnlyQueryResult, error)
}

// ReadOnlyQueryStreamer streams unbounded read-only query rows directly to a caller sink.
type ReadOnlyQueryStreamer interface {
	StreamReadOnlyQuery(
		ctx context.Context,
		cfg ServerConfig,
		dbName string,
		sqlText string,
		onColumns func(columns []string) error,
		onRow func(row []any) error,
	) (database string, rowCount int64, err error)
}

// EffectiveStreamExportTimeout normalizes streaming export timeouts to [5s, MaxStreamExportTimeout].
func EffectiveStreamExportTimeout(requested time.Duration) time.Duration {
	if requested <= 0 {
		return DefaultStreamExportTimeout
	}
	if requested < 5*time.Second {
		return 5 * time.Second
	}
	if requested > MaxStreamExportTimeout {
		return MaxStreamExportTimeout
	}
	return requested
}

// ClampQueryMaxRows bounds maxRows strictly to [1, MaxAllowedQueryRows] (defaulting <= 0 to DefaultMaxQueryRows).
func ClampQueryMaxRows(maxRows int) int {
	if maxRows <= 0 {
		return DefaultMaxQueryRows
	}
	if maxRows > MaxAllowedQueryRows {
		return MaxAllowedQueryRows
	}
	return maxRows
}

// EffectiveQueryTimeout normalizes ad-hoc query timeouts to [1s, MaxAdHocQueryTimeout].
func EffectiveQueryTimeout(requested time.Duration) time.Duration {
	if requested <= 0 {
		return DefaultAdHocQueryTimeout
	}
	if requested > MaxAdHocQueryTimeout {
		return MaxAdHocQueryTimeout
	}
	return requested
}

// NormalizeQueryCell converts database driver values into clean JSON-safe primitives.
func NormalizeQueryCell(v any) any {
	return normalizeQueryCellDepth(v, 0)
}

func normalizeQueryCellDepth(v any, depth int) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case time.Time:
		return val.UTC().Format(time.RFC3339Nano)
	case [16]byte:
		return formatUUIDBytes(val[:])
	case []byte:
		if utf8.Valid(val) {
			return truncateQueryCellText(string(val))
		}
		if len(val) == 16 {
			return formatUUIDBytes(val)
		}
		return truncateQueryCellText("0x" + hex.EncodeToString(val))
	case string:
		return truncateQueryCellText(val)
	case bool, int, int8, int16, int32, uint, uint8, uint16, uint32:
		return val
	case int64:
		if val > maxSafeJSInteger || val < -maxSafeJSInteger {
			return strconv.FormatInt(val, 10)
		}
		return val
	case uint64:
		if val > uint64(maxSafeJSInteger) {
			return strconv.FormatUint(val, 10)
		}
		return val
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return strconv.FormatFloat(f, 'g', -1, 32)
		}
		return val
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return strconv.FormatFloat(val, 'g', -1, 64)
		}
		return val
	case []any, map[string]any:
		if b, err := json.Marshal(val); err == nil {
			return truncateQueryCellText(string(b))
		}
		return truncateQueryCellText(fmt.Sprint(val))
	}

	if depth == 0 {
		if valuer, ok := v.(driver.Valuer); ok {
			if dv, err := valuer.Value(); err == nil {
				return normalizeQueryCellDepth(dv, depth+1)
			}
		}
	}
	if marshaler, ok := v.(json.Marshaler); ok {
		if raw, err := marshaler.MarshalJSON(); err == nil {
			trimmed := strings.TrimSpace(string(raw))
			if trimmed == "null" {
				return nil
			}
			var decodedStr string
			if strings.HasPrefix(trimmed, "\"") && json.Unmarshal(raw, &decodedStr) == nil {
				return truncateQueryCellText(decodedStr)
			}
			return truncateQueryCellText(trimmed)
		}
	}
	if stringer, ok := v.(fmt.Stringer); ok {
		return truncateQueryCellText(stringer.String())
	}
	return truncateQueryCellText(fmt.Sprint(v))
}

func truncateQueryCellText(s string) string {
	if len(s) <= MaxQueryCellBytes {
		return s
	}
	cut := MaxQueryCellBytes - len(cellTruncatedSuffix)
	if cut < 0 {
		cut = 0
	}
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + cellTruncatedSuffix
}

func formatUUIDBytes(b []byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

package scanner

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"
	"unicode/utf8"
)

const (
	DefaultMaxQueryRows        = 500
	MaxAllowedQueryRows        = 500
	DefaultAdHocQueryTimeout   = 20 * time.Second
	MaxAdHocQueryTimeout       = 30 * time.Second
	DefaultStreamExportTimeout = 5 * time.Minute
	MaxStreamExportTimeout     = 10 * time.Minute
)

// ReadOnlyQueryResult holds bounded read-only rows returned from a live database query.
type ReadOnlyQueryResult struct {
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	RowCount   int      `json:"row_count"`
	Truncated  bool     `json:"truncated"`
	MaxRows    int      `json:"max_rows"`
	DurationMS int64    `json:"duration_ms"`
	Database   string   `json:"database"`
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
			return string(val)
		}
		if len(val) == 16 {
			return formatUUIDBytes(val)
		}
		return "0x" + hex.EncodeToString(val)
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, string:
		return val
	default:
		return fmt.Sprint(val)
	}
}

func formatUUIDBytes(b []byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

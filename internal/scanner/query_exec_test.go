package scanner

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

type testValuer struct{ val any }

func (v testValuer) Value() (driver.Value, error) { return v.val, nil }

type testJSONMarshaler struct{}

func (testJSONMarshaler) MarshalJSON() ([]byte, error) { return []byte(`"01:02:03"`), nil }

type testStringer struct{}

func (testStringer) String() string { return "10.0.0.0/24" }

func TestNormalizeQueryCellTypesAndTruncation(t *testing.T) {
	// 1. NaN / Inf floats normalize to JSON-marshalable strings.
	for _, tc := range []struct {
		in   any
		want string
	}{
		{math.NaN(), "NaN"},
		{math.Inf(1), "+Inf"},
		{math.Inf(-1), "-Inf"},
		{float32(math.NaN()), "NaN"},
	} {
		got := NormalizeQueryCell(tc.in)
		if got != tc.want {
			t.Fatalf("NormalizeQueryCell(%v) = %#v, want %q", tc.in, got, tc.want)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Fatalf("json.Marshal(%#v) failed: %v", got, err)
		}
	}

	// 2. int64 / uint64 outside JS IEEE-754 safe integer range stringify cleanly; safe integers keep numeric type.
	if got := NormalizeQueryCell(int64(42)); got != int64(42) {
		t.Fatalf("expected safe int64(42) to remain numeric, got %T(%v)", got, got)
	}
	bigSigned := int64((1 << 53) + 5)
	if got := NormalizeQueryCell(bigSigned); got != "9007199254740997" {
		t.Fatalf("expected unsafe int64 stringified, got %#v", got)
	}
	bigNeg := -int64((1 << 53) + 9)
	if got := NormalizeQueryCell(bigNeg); got != "-9007199254741001" {
		t.Fatalf("expected unsafe negative int64 stringified, got %#v", got)
	}
	bigUnsigned := uint64((1 << 53) + 11)
	if got := NormalizeQueryCell(bigUnsigned); got != "9007199254741003" {
		t.Fatalf("expected unsafe uint64 stringified, got %#v", got)
	}

	// 3. driver.Valuer, json.Marshaler, fmt.Stringer, slices and maps serialize cleanly.
	if got := NormalizeQueryCell(testValuer{val: "123.45"}); got != "123.45" {
		t.Fatalf("Valuer failed: %#v", got)
	}
	if got := NormalizeQueryCell(testValuer{val: nil}); got != nil {
		t.Fatalf("nil Valuer failed: %#v", got)
	}
	if got := NormalizeQueryCell(testJSONMarshaler{}); got != "01:02:03" {
		t.Fatalf("json.Marshaler failed: %#v", got)
	}
	if got := NormalizeQueryCell(testStringer{}); got != "10.0.0.0/24" {
		t.Fatalf("Stringer failed: %#v", got)
	}
	if got := NormalizeQueryCell(map[string]any{"k": "v"}); got != `{"k":"v"}` {
		t.Fatalf("map failed: %#v", got)
	}
	if got := NormalizeQueryCell([]any{1, "a"}); got != `[1,"a"]` {
		t.Fatalf("slice failed: %#v", got)
	}

	// 4. Oversized strings and byte slices cap at MaxQueryCellBytes with truncation suffix.
	hugeStr := strings.Repeat("a", MaxQueryCellBytes+500)
	gotStr, ok := NormalizeQueryCell(hugeStr).(string)
	if !ok || len(gotStr) > MaxQueryCellBytes || !strings.HasSuffix(gotStr, "... [truncated]") {
		t.Fatalf("expected truncated string <= %d bytes, got len=%d ok=%v", MaxQueryCellBytes, len(gotStr), ok)
	}
	hugeBytes := bytes.Repeat([]byte("b"), MaxQueryCellBytes+500)
	gotBytesStr, ok := NormalizeQueryCell(hugeBytes).(string)
	if !ok || len(gotBytesStr) > MaxQueryCellBytes || !strings.HasSuffix(gotBytesStr, "... [truncated]") {
		t.Fatalf("expected truncated bytes <= %d bytes, got len=%d ok=%v", MaxQueryCellBytes, len(gotBytesStr), ok)
	}
}

package cam

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Small helpers that reproduce the JavaScript coercions the Node code relied on.

// jsNumber mimics JS Number(v) for the value shapes that come out of JSON.
func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		return jsNumberStr(x)
	}
	return math.NaN()
}

// jsNumberStr mimics JS Number("...") (decimal forms only).
func jsNumberStr(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9') && r != '.' && r != '-' && r != '+' && r != 'e' && r != 'E' {
			return math.NaN()
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

// numOr0 is Number(s) || 0.
func numOr0(s string) float64 {
	f := jsNumberStr(s)
	if math.IsNaN(f) {
		return 0
	}
	return f
}

// truthy mimics JS truthiness.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

// numStr formats a number the way a JS template literal does for ordinary values.
func numStr(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if f == 0 {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// jsString mimics String(v).
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case float64:
		return numStr(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return fmt.Sprint(v)
}

// jsRound is Math.round (halves go up).
func jsRound(f float64) float64 { return math.Floor(f + 0.5) }

// toInt32 is JS "x | 0".
func toInt32(f float64) int32 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	f = math.Trunc(f)
	f = math.Mod(f, 4294967296)
	return int32(uint32(int64(f)))
}

// isoMillis formats like Date.prototype.toISOString.
func isoMillis(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// isIPv4 is net.isIPv4 (dotted quad, no leading zeros).
func isIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 || (len(p) > 1 && p[0] == '0') {
			return false
		}
		n := 0
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
			n = n*10 + int(c-'0')
		}
		if n > 255 {
			return false
		}
	}
	return true
}

func nan() float64 { return math.NaN() }

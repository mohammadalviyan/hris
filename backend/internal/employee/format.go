package employee

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// maskID masks a 16-digit NIK or NPWP to its first and last four digits,
// e.g. 3174********0012. Shorter values keep only the last four.
func maskID(v string) string {
	if len(v) >= 16 {
		return v[:4] + strings.Repeat("*", len(v)-8) + v[len(v)-4:]
	}
	return maskTail(v)
}

// maskTail keeps the last four characters: ******7890.
func maskTail(v string) string {
	if len(v) <= 4 {
		return strings.Repeat("*", 6) + v
	}
	return strings.Repeat("*", 6) + v[len(v)-4:]
}

var monthsID = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// formatDate is the UI date format of docs/06-modules.md: 4 Des 2026.
func formatDate(d time.Time) string {
	return fmt.Sprintf("%d %s %d", d.Day(), monthsID[d.Month()-1], d.Year())
}

// formatRupiah is Rp12.500.000.
func formatRupiah(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-Rp" + b.String()
	}
	return "Rp" + b.String()
}

// date and helpers convert between time.Time dates (UTC midnight from
// pgx) and openapi dates.
func apiDate(t time.Time) openapi_types.Date { return openapi_types.Date{Time: t} }

func apiDatePtr(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	d := apiDate(*t)
	return &d
}

// day drops the clock and zone: dates compare as UTC midnights.
func day(d openapi_types.Date) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
}

func dayPtr(d *openapi_types.Date) *time.Time {
	if d == nil {
		return nil
	}
	t := day(*d)
	return &t
}

// daysBetween is the whole days from a to b (both dates).
func daysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}

func strPtr(s string) *string { return &s }

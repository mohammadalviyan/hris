package attendance

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/attendance/attendancedb"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

// Platform holiday types (holidays.type).
const (
	HolidayTypeNational        = "national"
	HolidayTypeCollectiveLeave = "collective_leave"
)

// Limits of a holidays import file.
const (
	maxImportBytes  = 1 << 20
	maxImportRows   = 2000
	maxHolidayName  = 200
	maxHolidaySrc   = 500
	holidaysCSVHead = "date,name,type,source"
)

// PlatformHoliday is one row of the platform table holidays: a national
// holiday or a cuti bersama day with its legal source.
type PlatformHoliday struct {
	Date   time.Time `json:"-"`
	Name   string    `json:"name"`
	Type   string    `json:"type"`
	Source string    `json:"source"`
}

// ErrInvalidHolidays wraps every problem found in a holidays file.
var ErrInvalidHolidays = errors.New("invalid holidays file")

// ParseHolidays reads a holidays file: CSV with the header
// "date,name,type,source" or a JSON array of objects with those keys.
// format is "csv" or "json". Dates are YYYY-MM-DD between 2000 and 2100,
// type is national or collective_leave, name and source are required. A
// (date, type) pair may appear once. All problems are reported together,
// each with its line (CSV) or index (JSON).
func ParseHolidays(r io.Reader, format string) ([]PlatformHoliday, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxImportBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read holidays file: %w", err)
	}
	if len(data) > maxImportBytes {
		return nil, fmt.Errorf("%w: larger than %d bytes", ErrInvalidHolidays, maxImportBytes)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: not UTF-8", ErrInvalidHolidays)
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))

	type raw struct {
		where                   string
		date, name, typ, source string
	}
	var rows []raw
	switch format {
	case "csv":
		cr := csv.NewReader(bytes.NewReader(data))
		cr.FieldsPerRecord = 4
		recs, err := cr.ReadAll()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidHolidays, err)
		}
		if len(recs) == 0 || strings.Join(recs[0], ",") != holidaysCSVHead {
			return nil, fmt.Errorf("%w: the first line must be %q", ErrInvalidHolidays, holidaysCSVHead)
		}
		for i, rec := range recs[1:] {
			rows = append(rows, raw{where: fmt.Sprintf("line %d", i+2), date: rec[0], name: rec[1], typ: rec[2], source: rec[3]})
		}
	case "json":
		var items []struct {
			Date   *string `json:"date"`
			Name   *string `json:"name"`
			Type   *string `json:"type"`
			Source *string `json:"source"`
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&items); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidHolidays, err)
		}
		for i, it := range items {
			rows = append(rows, raw{where: fmt.Sprintf("item %d", i), date: str(it.Date), name: str(it.Name), typ: str(it.Type), source: str(it.Source)})
		}
	default:
		return nil, fmt.Errorf("%w: unknown format %q (csv or json)", ErrInvalidHolidays, format)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: no holidays", ErrInvalidHolidays)
	}
	if len(rows) > maxImportRows {
		return nil, fmt.Errorf("%w: more than %d holidays", ErrInvalidHolidays, maxImportRows)
	}

	var problems []string
	seen := map[string]string{}
	out := make([]PlatformHoliday, 0, len(rows))
	for _, r := range rows {
		h := PlatformHoliday{Name: strings.TrimSpace(r.name), Type: strings.TrimSpace(r.typ), Source: strings.TrimSpace(r.source)}
		d, err := time.Parse(time.DateOnly, strings.TrimSpace(r.date))
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s: date %q is not YYYY-MM-DD", r.where, r.date))
		case d.Year() < MinHolidayYear || d.Year() > MaxHolidayYear:
			problems = append(problems, fmt.Sprintf("%s: date %s is outside %d-%d", r.where, r.date, MinHolidayYear, MaxHolidayYear))
		default:
			h.Date = d
		}
		switch n := utf8.RuneCountInString(h.Name); {
		case n == 0:
			problems = append(problems, r.where+": name is required")
		case n > maxHolidayName:
			problems = append(problems, fmt.Sprintf("%s: name is longer than %d characters", r.where, maxHolidayName))
		}
		if h.Type != HolidayTypeNational && h.Type != HolidayTypeCollectiveLeave {
			problems = append(problems, fmt.Sprintf("%s: type %q is not national or collective_leave", r.where, r.typ))
		}
		switch n := utf8.RuneCountInString(h.Source); {
		case n == 0:
			problems = append(problems, r.where+": source (legal basis) is required")
		case n > maxHolidaySrc:
			problems = append(problems, fmt.Sprintf("%s: source is longer than %d characters", r.where, maxHolidaySrc))
		}
		if !h.Date.IsZero() && (h.Type == HolidayTypeNational || h.Type == HolidayTypeCollectiveLeave) {
			k := h.key()
			if prev, dup := seen[k]; dup {
				problems = append(problems, fmt.Sprintf("%s: %s %s repeats %s", r.where, h.Date.Format(time.DateOnly), h.Type, prev))
			}
			seen[k] = r.where
		}
		out = append(out, h)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%w:\n  %s", ErrInvalidHolidays, strings.Join(problems, "\n  "))
	}
	return out, nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// key is the unique key of a platform holiday as DeleteHolidaysExcept
// spells it.
func (h PlatformHoliday) key() string { return h.Date.Format(time.DateOnly) + "|" + h.Type }

// ImportResult counts what ImportHolidays did.
type ImportResult struct {
	Inserted, Updated, Unchanged, Deleted int
	// Years are the calendar years in the file, ascending.
	Years []int
}

// ImportHolidays writes holidays into the platform table in one
// transaction on db, which must connect as the schema owner (hris_app may
// only read). Each (date, type) is inserted or, when it exists, gets the
// new name and source, so running the same file again changes nothing.
// With replace, holidays of the years in the file that the file does not
// list are deleted, for a year whose SKB changed a date.
func ImportHolidays(ctx context.Context, db platform.TxBeginner, holidays []PlatformHoliday, replace bool) (ImportResult, error) {
	var res ImportResult
	byYear := map[int][]string{}
	for _, h := range holidays {
		byYear[h.Date.Year()] = append(byYear[h.Date.Year()], h.key())
	}
	for y := range byYear {
		res.Years = append(res.Years, y)
	}
	slices.Sort(res.Years)
	err := platform.InTx(ctx, db, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := attendancedb.New(tx)
		for _, h := range holidays {
			inserted, err := q.UpsertHoliday(ctx, attendancedb.UpsertHolidayParams{Date: h.Date, Name: h.Name, Type: h.Type, Source: h.Source})
			switch {
			case isNoRows(err):
				res.Unchanged++
			case err != nil:
				return fmt.Errorf("upsert holiday %s: %w", h.key(), err)
			case inserted:
				res.Inserted++
			default:
				res.Updated++
			}
		}
		if !replace {
			return nil
		}
		for _, y := range res.Years {
			from, to := yearRange(int32(y)) //nolint:gosec // G115: years are 2000-2100
			n, err := q.DeleteHolidaysExcept(ctx, attendancedb.DeleteHolidaysExceptParams{FromDate: from, ToDate: to, KeepKeys: byYear[y]})
			if err != nil {
				return fmt.Errorf("delete holidays of %d: %w", y, err)
			}
			res.Deleted += int(n)
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return res, nil
}

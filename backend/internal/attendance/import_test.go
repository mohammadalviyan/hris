package attendance

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

func TestParseHolidays(t *testing.T) {
	csvOK := "\uFEFFdate,name,type,source\n" +
		"2092-01-01,Tahun baru,national,SKB uji\n" +
		"2092-01-02,\"Cuti, bersama\",collective_leave,SKB uji\n"
	got, err := ParseHolidays(strings.NewReader(csvOK), "csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Name != "Cuti, bersama" || got[1].Type != HolidayTypeCollectiveLeave ||
		!got[0].Date.Equal(time.Date(2092, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("parsed = %+v", got)
	}

	jsonOK := `[{"date": "2092-01-01", "name": "Tahun baru", "type": "national", "source": "SKB uji"}]`
	if got, err := ParseHolidays(strings.NewReader(jsonOK), "json"); err != nil || len(got) != 1 {
		t.Fatalf("json = %+v, %v", got, err)
	}

	for name, tc := range map[string]struct {
		body, format string
		want         []string
	}{
		"bad header":   {body: "tanggal,nama,jenis,sumber\n2092-01-01,a,national,b\n", format: "csv", want: []string{"first line"}},
		"no rows":      {body: "date,name,type,source\n", format: "csv", want: []string{"no holidays"}},
		"wrong fields": {body: "date,name,type,source\n2092-01-01,a,national\n", format: "csv", want: []string{"wrong number of fields"}},
		"every problem at once": {
			body: "date,name,type,source\n" +
				"01/01/2092,a,national,b\n" +
				"1999-12-31,a,national,b\n" +
				"2092-01-03,,libur,\n" +
				"2092-01-04,a,national,b\n" +
				"2092-01-04,b,national,b\n",
			format: "csv",
			want: []string{
				"line 2: date \"01/01/2092\"", "line 3: date 1999-12-31 is outside", "line 4: name is required",
				"line 4: type \"libur\"", "line 4: source", "line 6: 2092-01-04 national repeats line 5",
			},
		},
		"json unknown key": {body: `[{"date": "2092-01-01", "name": "a", "type": "national", "source": "b", "x": 1}]`, format: "json", want: []string{"unknown field"}},
		"unknown format":   {body: "x", format: "xml", want: []string{"unknown format"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseHolidays(strings.NewReader(tc.body), tc.format)
			if !errors.Is(err, ErrInvalidHolidays) {
				t.Fatalf("err = %v, want ErrInvalidHolidays", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

// TestSeedFiles checks the shipped holiday files parse and hold the counts
// of their SKB (backend/seed/holidays/README.md).
func TestSeedFiles(t *testing.T) {
	want := map[string][2]int{ // file: national, collective_leave
		"2026.csv": {17, 8},
		"2027.csv": {18, 8},
	}
	files, err := filepath.Glob("../../seed/holidays/*.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(want) {
		t.Fatalf("seed files = %v, want %d (update this test with a new year)", files, len(want))
	}
	for _, path := range files {
		r, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseHolidays(r, "csv")
		_ = r.Close()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		year := strings.TrimSuffix(filepath.Base(path), ".csv")
		var counts [2]int
		for _, h := range got {
			if h.Date.Format("2006") != year {
				t.Errorf("%s: %s is not in %s", path, h.Date.Format(time.DateOnly), year)
			}
			if !strings.HasPrefix(h.Source, "SKB ") {
				t.Errorf("%s: %s has source %q", path, h.Date.Format(time.DateOnly), h.Source)
			}
			if h.Type == HolidayTypeNational {
				counts[0]++
			} else {
				counts[1]++
			}
		}
		if counts != want[filepath.Base(path)] {
			t.Errorf("%s: national, cuti bersama = %v, want %v", path, counts, want[filepath.Base(path)])
		}
	}
}

func TestImportHolidays(t *testing.T) {
	_, owner := dbtest.Open(t)
	const year = 2092
	cleanupYear(t, owner, year)
	a := PlatformHoliday{Date: day("2092-01-01"), Name: "Tahun baru", Type: HolidayTypeNational, Source: "SKB uji"}
	b := PlatformHoliday{Date: day("2092-03-01"), Name: "Cuti bersama", Type: HolidayTypeCollectiveLeave, Source: "SKB uji"}
	c := PlatformHoliday{Date: day("2092-03-01"), Name: "Hari raya", Type: HolidayTypeNational, Source: "SKB uji"}

	res, err := ImportHolidays(t.Context(), owner, []PlatformHoliday{a, b, c}, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 3 || len(res.Years) != 1 || res.Years[0] != year {
		t.Fatalf("first import = %+v", res)
	}
	res, err = ImportHolidays(t.Context(), owner, []PlatformHoliday{a, b, c}, false)
	if err != nil || res.Unchanged != 3 || res.Inserted+res.Updated != 0 {
		t.Fatalf("second import = %+v, %v", res, err)
	}

	// A revised SKB: one name changes, one date moves.
	a.Source = "SKB uji (revisi)"
	moved := c
	moved.Date = day("2092-03-02")
	res, err = ImportHolidays(t.Context(), owner, []PlatformHoliday{a, b, moved}, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || res.Inserted != 1 || res.Unchanged != 1 || res.Deleted != 1 {
		t.Fatalf("replace import = %+v", res)
	}
	var n int
	var source string
	if err := owner.QueryRow(t.Context(), `SELECT count(*), max(source) FILTER (WHERE date = '2092-01-01')
		FROM holidays WHERE extract(year FROM date) = $1`, year).Scan(&n, &source); err != nil {
		t.Fatal(err)
	}
	if n != 3 || source != "SKB uji (revisi)" {
		t.Fatalf("rows = %d, source = %q", n, source)
	}

	// The app role reads the table but cannot write it.
	app, _ := dbtest.Open(t)
	if _, err := ImportHolidays(t.Context(), app, []PlatformHoliday{a}, false); err == nil {
		t.Fatal("hris_app wrote the platform table holidays")
	}
}

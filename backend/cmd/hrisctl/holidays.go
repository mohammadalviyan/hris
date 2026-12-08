package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mohammadalviyan/hris/backend/internal/attendance"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

const holidaysUsage = `Usage:
  hrisctl holidays import --file <path> [--format csv|json] [--replace]

Subcommands:
  import   Load national holidays and cuti bersama into the platform table
           holidays (one row per date and type, with its legal source)
`

const holidaysImportUsage = `Usage:
  hrisctl holidays import --file <path> [--format csv|json] [--replace]

The file lists national holidays (type national) and cuti bersama (type
collective_leave), each with its legal source, e.g. the SKB 3 Menteri:

  CSV   header "date,name,type,source", one holiday per line
  JSON  [{"date": "2026-01-01", "name": "...", "type": "national", "source": "..."}]

Dates are YYYY-MM-DD. A holiday spanning two days is two lines. Importing
the same file again changes nothing; a (date, type) already stored gets the
name and source of the file. With --replace, holidays of the years in the
file that the file does not list are deleted (for a revised SKB).
Seed files: backend/seed/holidays.

Flags:
`

func (c cli) runHolidays(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(c.stderr, holidaysUsage)
		return exitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(c.stdout, holidaysUsage)
		return exitOK
	case "import":
		return c.runHolidaysImport(ctx, args[1:])
	default:
		fmt.Fprintf(c.stderr, "hrisctl holidays: unknown subcommand %q\n\n%s", args[0], holidaysUsage)
		return exitUsage
	}
}

func (c cli) runHolidaysImport(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("hrisctl holidays import", flag.ContinueOnError)
	fs.SetOutput(c.stderr)
	file := fs.String("file", "", "path of the CSV or JSON holidays file")
	format := fs.String("format", "", "csv or json (default: from the file extension)")
	replace := fs.Bool("replace", false, "delete holidays of the file's years that the file does not list")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, holidaysImportUsage)
		fs.SetOutput(w)
		fs.PrintDefaults()
		fs.SetOutput(c.stderr)
	}
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(c.stdout)
			return exitOK
		}
		printUsage(c.stderr)
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.stderr, "hrisctl holidays import: unexpected arguments %s\n", strings.Join(fs.Args(), " "))
		return exitUsage
	}
	if strings.TrimSpace(*file) == "" {
		fmt.Fprintln(c.stderr, "hrisctl holidays import: missing required flag --file")
		return exitUsage
	}
	f := strings.ToLower(strings.TrimSpace(*format))
	if f == "" {
		f = strings.TrimPrefix(strings.ToLower(filepath.Ext(*file)), ".")
	}
	if f != "csv" && f != "json" {
		fmt.Fprintf(c.stderr, "hrisctl holidays import: cannot tell the format of %s; pass --format csv or --format json\n", *file)
		return exitUsage
	}
	ownerURL, _ := c.env("DATABASE_OWNER_URL")
	if ownerURL = strings.TrimSpace(ownerURL); ownerURL == "" {
		fmt.Fprintln(c.stderr, "hrisctl holidays import: config: DATABASE_OWNER_URL is required")
		return exitUsage
	}

	r, err := os.Open(*file)
	if err != nil {
		fmt.Fprintf(c.stderr, "hrisctl holidays import: %v\n", err)
		return exitUsage
	}
	holidays, err := attendance.ParseHolidays(r, f)
	_ = r.Close()
	if err != nil {
		fmt.Fprintf(c.stderr, "hrisctl holidays import: %s: %v\nNothing was imported.\n", *file, err)
		return exitUsage
	}

	pool, err := platform.NewPool(ctx, ownerURL)
	if err != nil {
		fmt.Fprintf(c.stderr, "hrisctl holidays import: %v\n", err)
		return exitError
	}
	defer pool.Close()
	res, err := attendance.ImportHolidays(ctx, pool, holidays, *replace)
	if err != nil {
		fmt.Fprintf(c.stderr, "hrisctl holidays import: %v\nNothing was imported.\n", err)
		return exitError
	}
	years := make([]string, len(res.Years))
	for i, y := range res.Years {
		years[i] = fmt.Sprint(y)
	}
	fmt.Fprintf(c.stdout, "Imported %d holidays for %s from %s: %d added, %d updated, %d unchanged",
		len(holidays), strings.Join(years, ", "), *file, res.Inserted, res.Updated, res.Unchanged)
	if *replace {
		fmt.Fprintf(c.stdout, ", %d removed", res.Deleted)
	}
	fmt.Fprintln(c.stdout, ".")
	return exitOK
}

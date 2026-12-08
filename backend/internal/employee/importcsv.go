package employee

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// Limits of one CSV import (docs/04-api.md).
const (
	importMaxBytes   = 2 << 20
	importMaxRows    = 2000
	importMaxColumns = 60
	// importMaxCell bounds one cell; longer values are too long for every
	// field anyway.
	importMaxCell = 1000
)

// csvFile is a parsed upload: the detected delimiter, the trimmed headers
// and the data rows that are not blank.
type csvFile struct {
	delimiter rune
	headers   []string
	rows      []csvRow
}

// csvRow is one data row: its line in the file (header = 1) and one
// trimmed cell per header.
type csvRow struct {
	line  int
	cells []string
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// fileError is a 422 on the multipart part `file`.
func fileError(code, message string) error {
	return invalid(fieldError("file", code, message))
}

// parseImportCSV reads an upload: UTF-8 with or without BOM, delimiter `,`
// or `;` taken from the header line (an Excel `sep=;` first line is
// honored), at most importMaxRows data rows of importMaxColumns columns.
// Blank rows are skipped; short rows are padded, extra trailing cells must
// be empty.
func parseImportCSV(data []byte) (csvFile, error) {
	var out csvFile
	if len(data) > importMaxBytes {
		return out, fileError(httpapi.FieldCodeTooLarge, "File lebih dari 2 MB. Pecah menjadi beberapa file.")
	}
	data = bytes.TrimPrefix(data, utf8BOM)
	if !utf8.Valid(data) {
		return out, fileError(httpapi.FieldCodeInvalidFormat,
			"File bukan teks UTF-8. Di Excel, simpan sebagai \"CSV UTF-8 (Comma delimited)\".")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return out, fileError(httpapi.FieldCodeRequired, "File kosong.")
	}
	lineOffset := 0
	first, _, _ := bytes.Cut(data, []byte("\n"))
	first = bytes.TrimRight(first, "\r")
	if s := strings.ToLower(string(first)); len(s) == 5 && strings.HasPrefix(s, "sep=") && (s[4] == ',' || s[4] == ';') {
		out.delimiter = rune(s[4])
		data = data[len(first):]
		data = bytes.TrimLeft(data, "\r\n")
		lineOffset = 1
	} else {
		out.delimiter = detectDelimiter(string(first))
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = out.delimiter
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return out, fileError(httpapi.FieldCodeRequired, "File kosong.")
	}
	if err != nil {
		return out, csvError(err, lineOffset)
	}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}
	// Excel may leave empty columns after the last one.
	for len(header) > 0 && header[len(header)-1] == "" {
		header = header[:len(header)-1]
	}
	if len(header) == 0 {
		return out, fileError(httpapi.FieldCodeInvalidFormat, "Baris pertama harus berisi judul kolom.")
	}
	if len(header) > importMaxColumns {
		return out, fileError(httpapi.FieldCodeInvalidFormat, fmt.Sprintf("File punya lebih dari %d kolom.", importMaxColumns))
	}
	seen := map[string]int{}
	for i, h := range header {
		if h == "" {
			return out, fileError(httpapi.FieldCodeInvalidFormat, fmt.Sprintf("Judul kolom ke-%d kosong.", i+1))
		}
		n := normalizeHeader(h)
		if n == "" {
			n = h
		}
		if j, ok := seen[n]; ok {
			return out, fileError(httpapi.FieldCodeInvalidFormat,
				fmt.Sprintf("Judul kolom \"%s\" muncul dua kali (kolom ke-%d dan ke-%d).", h, j+1, i+1))
		}
		seen[n] = i
	}
	out.headers = header

	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return out, csvError(err, lineOffset)
		}
		line, _ := r.FieldPos(0)
		line += lineOffset
		blank := true
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
			if rec[i] != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		if len(rec) > len(header) {
			for _, v := range rec[len(header):] {
				if v != "" {
					return out, fileError(httpapi.FieldCodeInvalidFormat,
						fmt.Sprintf("Baris %d punya lebih banyak kolom daripada judul kolom.", line))
				}
			}
			rec = rec[:len(header)]
		}
		for len(rec) < len(header) {
			rec = append(rec, "")
		}
		for _, v := range rec {
			if utf8.RuneCountInString(v) > importMaxCell {
				return out, fileError(httpapi.FieldCodeInvalidFormat,
					fmt.Sprintf("Baris %d berisi sel lebih dari %d karakter.", line, importMaxCell))
			}
		}
		if len(out.rows) == importMaxRows {
			return out, fileError(httpapi.FieldCodeTooLarge,
				fmt.Sprintf("File berisi lebih dari %d baris data. Pecah menjadi beberapa file.", importMaxRows))
		}
		out.rows = append(out.rows, csvRow{line: line, cells: rec})
	}
	if len(out.rows) == 0 {
		return out, fileError(httpapi.FieldCodeRequired, "File tidak berisi baris data di bawah judul kolom.")
	}
	return out, nil
}

// detectDelimiter picks `;` or `,` by which appears more often outside
// quotes in the header line (`,` on a tie).
func detectDelimiter(line string) rune {
	var commas, semis int
	quoted := false
	for _, r := range line {
		switch r {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				commas++
			}
		case ';':
			if !quoted {
				semis++
			}
		}
	}
	if semis > commas {
		return ';'
	}
	return ','
}

func csvError(err error, lineOffset int) error {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		msg := fmt.Sprintf("Baris %d tidak bisa dibaca", pe.StartLine+lineOffset)
		if errors.Is(pe.Err, csv.ErrQuote) || errors.Is(pe.Err, csv.ErrBareQuote) {
			msg += ": tanda kutip tidak tertutup atau tidak pada tempatnya"
		}
		return fileError(httpapi.FieldCodeInvalidFormat, msg+".")
	}
	return fmt.Errorf("employee: read csv: %w", err)
}

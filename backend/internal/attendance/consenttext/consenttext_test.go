package consenttext

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
)

// TestEveryTextParses: every released version stays readable, and the
// current biometric text covers what docs/09-ui-spec.md T04 asks for.
func TestEveryTextParses(t *testing.T) {
	names, err := fs.Glob(files, "*.md")
	if err != nil || len(names) == 0 {
		t.Fatalf("texts: %v %v", names, err)
	}
	for _, n := range names {
		if _, err := Load(Biometric, strings.TrimSuffix(n, ".md")); err != nil {
			t.Error(err)
		}
	}
	cur, err := Current(Biometric)
	if err != nil {
		t.Fatal(err)
	}
	var headings []string
	for _, s := range cur.Sections {
		headings = append(headings, s.Heading)
	}
	for _, want := range []string{"Tujuan", "Lokasi penyimpanan", "Masa penyimpanan", "Cara mencabut persetujuan"} {
		if !slices.Contains(headings, want) {
			t.Errorf("current text has no %q section: %v", want, headings)
		}
	}
	if !strings.Contains(cur.Agreement, "menyetujui") {
		t.Errorf("agreement = %q", cur.Agreement)
	}
	if _, err := Current("other"); err == nil {
		t.Error("unknown kind: want an error")
	}
}

func TestParseRejectsBrokenTexts(t *testing.T) {
	for _, raw := range []string{
		"# T\n\nBerlaku: 2026-12-08\n\n## A\n\nisi\n",                        // no agreement
		"# T\n\nBerlaku: 2026-13-01\n\n## A\n\nisi\n\n## Pernyataan\n\nya\n", // bad date
		"# T\n\nBerlaku: 2026-12-08\n\n## A\n\n## Pernyataan\n\nya\n",        // empty section
		"teks lepas\n",
	} {
		if _, err := parse(raw); err == nil {
			t.Errorf("parse(%q): want an error", raw)
		}
	}
}

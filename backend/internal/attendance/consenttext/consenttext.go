// Package consenttext holds the versioned consent texts employees accept
// (UU PDP, Law 27/2022). The text of a version never changes once
// released: a change in wording is a new file and a new version, and the
// version accepted is stored with each consent.
//
// File format (Markdown subset): "# Title", a line "Berlaku: YYYY-MM-DD",
// then "## Heading" sections whose paragraphs are separated by blank
// lines. The last section, "## Pernyataan", is the agreement sentence for
// the checkbox and is not part of the sections.
package consenttext

import (
	"embed"
	"fmt"
	"strings"
	"time"
)

// Kind is the kind of consent.
type Kind string

// Kinds of consent.
const Biometric Kind = "biometric"

// Section is one heading with its paragraphs.
type Section struct {
	Heading    string
	Paragraphs []string
}

// Text is one version of a consent text.
type Text struct {
	Kind          Kind
	Version       string
	Title         string
	EffectiveFrom time.Time
	Sections      []Section
	Agreement     string
}

//go:embed *.md
var files embed.FS

// current is the version of each kind that new consents must accept.
var current = map[Kind]string{Biometric: "biometric-v1"}

// Current returns the text new consents of kind must accept.
func Current(kind Kind) (Text, error) {
	v, ok := current[kind]
	if !ok {
		return Text{}, fmt.Errorf("consenttext: unknown kind %q", kind)
	}
	return Load(kind, v)
}

// Load parses version v of kind.
func Load(kind Kind, v string) (Text, error) {
	raw, err := files.ReadFile(v + ".md")
	if err != nil {
		return Text{}, fmt.Errorf("consenttext: %s: %w", v, err)
	}
	t, err := parse(string(raw))
	if err != nil {
		return Text{}, fmt.Errorf("consenttext: %s: %w", v, err)
	}
	t.Kind, t.Version = kind, v
	return t, nil
}

const agreementHeading = "Pernyataan"

func parse(raw string) (Text, error) {
	var t Text
	var sec *Section
	var para []string
	flush := func() {
		if sec != nil && len(para) > 0 {
			sec.Paragraphs = append(sec.Paragraphs, strings.Join(para, " "))
		}
		para = nil
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "## "):
			flush()
			t.Sections = append(t.Sections, Section{Heading: strings.TrimPrefix(line, "## ")})
			sec = &t.Sections[len(t.Sections)-1]
		case strings.HasPrefix(line, "# "):
			t.Title = strings.TrimPrefix(line, "# ")
		case strings.HasPrefix(line, "Berlaku: ") && sec == nil:
			d, err := time.Parse(time.DateOnly, strings.TrimPrefix(line, "Berlaku: "))
			if err != nil {
				return t, fmt.Errorf("effective date: %w", err)
			}
			t.EffectiveFrom = d
		case line == "":
			flush()
		case sec == nil:
			return t, fmt.Errorf("text before the first section: %q", line)
		default:
			para = append(para, line)
		}
	}
	flush()
	if n := len(t.Sections); n < 2 || t.Sections[n-1].Heading != agreementHeading || len(t.Sections[n-1].Paragraphs) != 1 {
		return t, fmt.Errorf("want sections ending with one %q paragraph", agreementHeading)
	}
	t.Agreement = t.Sections[len(t.Sections)-1].Paragraphs[0]
	t.Sections = t.Sections[:len(t.Sections)-1]
	if t.Title == "" || t.EffectiveFrom.IsZero() {
		return t, fmt.Errorf("missing title or effective date")
	}
	for _, s := range t.Sections {
		if len(s.Paragraphs) == 0 {
			return t, fmt.Errorf("section %q is empty", s.Heading)
		}
	}
	return t, nil
}

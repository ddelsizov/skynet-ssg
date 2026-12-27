package labels_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ddelsizov/skynet-ssg/internal/labels"
)

func TestFor(t *testing.T) {
	if l := labels.For("bg", nil); l["home"] != "Начало" {
		t.Errorf("bg home = %q", l["home"])
	}
	// A region subtag falls back to the base language; custom words win.
	l := labels.For("bg-BG", map[string]string{"home": "Mine"})
	if l["home"] != "Mine" || l["tags"] != "Етикети" {
		t.Errorf("bg-BG with custom: home = %q, tags = %q", l["home"], l["tags"])
	}
	// An unknown language gets English, and the map is a fresh copy.
	l = labels.For("fr", nil)
	if l["home"] != "Home" {
		t.Errorf("fr home = %q", l["home"])
	}
	l["home"] = "changed"
	if labels.For("fr", nil)["home"] != "Home" {
		t.Error("For must not share its map between calls")
	}
}

func TestCheck(t *testing.T) {
	w := labels.Check(map[string]string{"nope": "x", "months": "a, b"})
	if len(w) != 2 {
		t.Errorf("warnings = %v, want 2", w)
	}
	if w := labels.Check(map[string]string{"months": "1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12"}); len(w) != 0 {
		t.Errorf("warnings = %v, want none", w)
	}
}

func TestFormatter(t *testing.T) {
	day := time.Date(2026, 3, 2, 15, 4, 5, 0, time.UTC)
	if got := labels.NewFormatter(labels.For("en", nil)).Format(day); got != "March 2, 2026" {
		t.Errorf("en = %q", got)
	}
	if got := labels.NewFormatter(labels.For("bg", nil)).Format(day); got != "2 март 2026 г." {
		t.Errorf("bg = %q", got)
	}
	// Tokens in another order, and a custom pattern.
	f := labels.NewFormatter(map[string]string{"date": "{year}-{month}-{day}", "months": "jan, feb, mar, apr, may, jun, jul, aug, sep, oct, nov, dec"})
	if got := f.Format(day); got != "2026-mar-2" {
		t.Errorf("custom = %q", got)
	}
	// A months list that is not 12 names falls back to the English month.
	f = labels.NewFormatter(map[string]string{"date": "{day} {month} {year}", "months": "only, three, names"})
	if got := f.Format(day); got != "2 March 2026" {
		t.Errorf("short months = %q", got)
	}
	// A pattern without tokens stays as it is.
	f = labels.NewFormatter(map[string]string{"date": "always", "months": ""})
	if got := f.Format(day); got != "always" {
		t.Errorf("no tokens = %q", got)
	}
	if !strings.Contains(labels.For("en", nil)["date"], "{day}") {
		t.Error("the english date pattern must have tokens")
	}
}

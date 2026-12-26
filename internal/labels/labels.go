// Package labels holds the words that the built-in templates add to a site, in
// the languages that skynet-ssg knows.
package labels

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

var english = map[string]string{
	"home":            "Home",
	"posts":           "Posts",
	"pages":           "Pages",
	"posts_and_pages": "Posts & Pages",
	"tags":            "Tags",
	"tag":             "Tag",
	"subpages":        "Subpages",
	"empty":           "No content yet.",
	"newer":           "← Newer",
	"older":           "Older →",
	"page_of":         "Page {n} of {total}",
	"updated":         "Updated",
	"menu":            "Main menu",
	"breadcrumb":      "Breadcrumb",
	"skip":            "Skip to content",
	"built_with":      "Built with",
	"theme_by":        "Theme by",
	"return_home":     "← Return home",

	"not_found":         "Not Found",
	"not_found_text":    "The page you requested could not be found.",
	"server_error":      "Server Error",
	"server_error_text": "Something went wrong. Please try again later.",
	"forbidden":         "Forbidden",
	"forbidden_text":    "You do not have permission to access this page.",

	"date":   "{month} {day}, {year}",
	"months": "January, February, March, April, May, June, July, August, September, October, November, December",
}

var byLanguage = map[string]map[string]string{
	"en": english,
	"bg": {
		"home":            "Начало",
		"posts":           "Публикации",
		"pages":           "Страници",
		"posts_and_pages": "Публикации и страници",
		"tags":            "Етикети",
		"tag":             "Етикет",
		"subpages":        "Подстраници",
		"empty":           "Все още няма съдържание.",
		"newer":           "← По-нови",
		"older":           "По-стари →",
		"page_of":         "Страница {n} от {total}",
		"updated":         "Обновено на",
		"menu":            "Главно меню",
		"breadcrumb":      "Навигационна пътека",
		"skip":            "Към съдържанието",
		"built_with":      "Създадено с",
		"theme_by":        "Тема:",
		"return_home":     "← Към началото",

		"not_found":         "Страницата не е намерена",
		"not_found_text":    "Търсената страница не беше намерена.",
		"server_error":      "Грешка в сървъра",
		"server_error_text": "Нещо се обърка. Моля, опитайте отново по-късно.",
		"forbidden":         "Достъпът е отказан",
		"forbidden_text":    "Нямате права за достъп до тази страница.",

		"date":   "{day} {month} {year} г.",
		"months": "януари, февруари, март, април, май, юни, юли, август, септември, октомври, ноември, декември",
	},
}

// For returns the labels of a language such as "bg" or "bg-BG", replaced by
// those in custom. What a language lacks is in English.
func For(language string, custom map[string]string) map[string]string {
	l := maps.Clone(english)
	base, _, _ := strings.Cut(strings.ToLower(language), "-")
	maps.Copy(l, byLanguage[base])
	maps.Copy(l, custom)
	return l
}

// Check describes entries of custom that have no effect.
func Check(custom map[string]string) (warnings []string) {
	for _, k := range slices.Sorted(maps.Keys(custom)) {
		if _, ok := english[k]; !ok {
			warnings = append(warnings, fmt.Sprintf("labels has no %q; use one of %s", k, strings.Join(slices.Sorted(maps.Keys(english)), ", ")))
		}
	}
	if m, ok := custom["months"]; ok && len(strings.Split(m, ",")) != 12 {
		warnings = append(warnings, "labels.months must be 12 names with commas between them")
	}
	return warnings
}

// Date writes the day of t in the form of labels.
func Date(labels map[string]string, t time.Time) string {
	month := t.Month().String()
	if names := strings.Split(labels["months"], ","); len(names) == 12 {
		month = strings.TrimSpace(names[t.Month()-1])
	}
	return strings.NewReplacer("{day}", strconv.Itoa(t.Day()), "{month}", month, "{year}", t.Format("2006")).Replace(labels["date"])
}

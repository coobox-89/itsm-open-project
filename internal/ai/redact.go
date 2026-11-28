package ai

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Redactor replaces personal data with reversible placeholders before text
// leaves the platform, and restores it in the model's answer.
type Redactor struct {
	rules []rule
}

type rule struct {
	kind string
	re   *regexp.Regexp
}

// NewRedactor returns the default rules for Italian and international data.
// Order matters: longer, more specific patterns run first.
func NewRedactor() *Redactor {
	return &Redactor{rules: []rule{
		{"EMAIL", regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)},
		{"IBAN", regexp.MustCompile(`(?i)\b[A-Z]{2}\d{2}(?:\s?[A-Z0-9]){11,30}\b`)},
		{"CF", regexp.MustCompile(`(?i)\b[A-Z]{6}\d{2}[A-EHLMPR-T]\d{2}[A-Z]\d{3}[A-Z]\b`)},
		{"IP", regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)\b`)},
		{"PHONE", regexp.MustCompile(`(?:\+|00)\d{2}[\s.\-]?\d{2,4}(?:[\s.\-]?\d{2,4}){2,3}\b|\b3\d{2}[\s.\-]?\d{3}[\s.\-]?\d{3,4}\b|\b0\d{1,3}[\s.\-]?\d{5,8}\b`)},
		{"PIVA", regexp.MustCompile(`\b\d{11}\b`)},
	}}
}

// Redaction holds the mapping needed to restore the original values.
type Redaction struct {
	Text    string
	mapping map[string]string
}

// Count returns how many values were masked.
func (r Redaction) Count() int { return len(r.mapping) }

// Redact masks personal data in text.
func (rd *Redactor) Redact(text string) Redaction {
	mapping := map[string]string{}
	seen := map[string]string{}
	counters := map[string]int{}
	out := text
	for _, ru := range rd.rules {
		out = ru.re.ReplaceAllStringFunc(out, func(m string) string {
			if strings.HasPrefix(m, "[") { // already a placeholder
				return m
			}
			if ph, ok := seen[m]; ok {
				return ph
			}
			counters[ru.kind]++
			ph := fmt.Sprintf("[%s_%d]", ru.kind, counters[ru.kind])
			seen[m] = ph
			mapping[ph] = m
			return ph
		})
	}
	return Redaction{Text: out, mapping: mapping}
}

// Restore puts the original values back into a model's answer.
func (r Redaction) Restore(text string) string {
	// Replace longer placeholders first so [EMAIL_10] is not hit by [EMAIL_1].
	keys := make([]string, 0, len(r.mapping))
	for k := range r.mapping {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		text = strings.ReplaceAll(text, k, r.mapping[k])
	}
	return text
}

// Package premiere models title-level plans, not availability or episode schedules.
package premiere

import (
	"time"

	"github.com/khordestan/anime-intelligence/internal/publicref"
)

// Plan preserves exactly the precision announced by a publisher. Period is
// either a calendar month (YYYY-MM) or a civil day (YYYY-MM-DD).
type Plan struct {
	Period    string `json:"period"`
	Reference string `json:"reference"`
}

func (p *Plan) calendarPeriod() (time.Time, string, bool) {
	if p == nil {
		return time.Time{}, "", false
	}
	const month = "2006-01"
	layout := time.DateOnly
	if len(p.Period) == len(month) {
		layout = month
	}
	value, err := time.Parse(layout, p.Period)
	return value, layout, err == nil && value.Year() >= 1900 && value.Format(layout) == p.Period
}

// ValidFor excludes plans on titles no longer marked announced and refuses
// contradictions with the selected release year when one is known.
func (p *Plan) ValidFor(status string, year int) bool {
	value, _, ok := p.calendarPeriod()
	return ok && status == "ANNOUNCED" && (year == 0 || value.Year() == year) && publicref.Valid(p.Reference)
}

// NotPassed compares civil-date labels at the evidence precision. A month
// remains upcoming until it ends, without treating its first day as exact.
func (p *Plan) NotPassed(asOf time.Time) bool {
	_, layout, ok := p.calendarPeriod()
	return ok && p.Period >= asOf.UTC().Format(layout)
}

package premiere

import (
	"testing"
	"time"
)

func TestYearOnlyPlanRetainsYearWithoutInventingADate(t *testing.T) {
	plan := &Plan{Period: "2027", Reference: "https://publisher.example.com/announcement"}
	if !plan.ValidFor("ANNOUNCED", 2027) || !plan.ValidFor("ANNOUNCED", 0) ||
		plan.ValidFor("ANNOUNCED", 2028) || plan.ValidFor("FINISHED", 2027) {
		t.Fatal("year precision must remain tied to the exact announced edition")
	}
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 23, 59, 0, 0, time.UTC) }
	if !plan.NotPassed(at(2026, time.December, 31)) || !plan.NotPassed(at(2027, time.December, 31)) ||
		plan.NotPassed(at(2028, time.January, 1)) || plan.Period != "2027" {
		t.Fatal("year-only plan was lost or compared at a fabricated day or month")
	}
}

func TestPublishedPlanKeepsItsCivilPrecisionAndScope(t *testing.T) {
	const source = "https://publisher.example.com/announcement"
	for _, period := range []string{"2027-10", "2027-10-10", "2028-02-29"} {
		plan := &Plan{Period: period, Reference: source}
		if !plan.ValidFor("ANNOUNCED", 0) || plan.ValidFor("RELEASING", 0) || plan.ValidFor("ANNOUNCED", 2030) {
			t.Fatalf("invalid scope for %s", period)
		}
	}
	for _, period := range []string{"27", "20270", "1890", "2027 ", "2027-2", "2027-02-29", "2027-10-10T00:00:00Z", "2027-10-10Z", "1890-01", "2027-13"} {
		if (&Plan{Period: period, Reference: source}).ValidFor("ANNOUNCED", 0) {
			t.Fatalf("accepted noncanonical plan period %s", period)
		}
	}
	for _, url := range []string{"http://publisher.com/path", "https://u@publisher.com/path", "https://publisher.com/path?token=x", "https://publisher.com:443/path", "https://127.0.0.1/path", "https://a.internal/path"} {
		if (&Plan{Period: "2027-10", Reference: url}).ValidFor("ANNOUNCED", 0) {
			t.Fatal("accepted a nonpublic plan reference")
		}
	}
	month, day := &Plan{Period: "2027-10", Reference: source}, &Plan{Period: "2027-10-10", Reference: source}
	at := func(month time.Month, day int) time.Time { return time.Date(2027, month, day, 23, 59, 0, 0, time.UTC) }
	if !month.NotPassed(at(time.October, 31)) || month.NotPassed(at(time.November, 1)) ||
		!day.NotPassed(at(time.October, 10)) || day.NotPassed(at(time.October, 11)) {
		t.Fatal("premiere plan compared at an invented precision")
	}
}

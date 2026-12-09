package catalog

import (
	"slices"
	"testing"
)

func TestExplicitPremierePhrasingUsesReleaseEvidence(t *testing.T) {
	for _, tc := range []struct{ question, field string }{
		{"When will the third season of Shangri-La Frontier premiere?", "upcomingSchedule"},
		{"When is the premiere?", "upcomingSchedule"},
		{"فصل سوم فریرن کی شروع می‌شه؟", "upcomingSchedule"},
		{"When did episode 7 premiere?", "confirmedReleases"},
		{"What year did Frieren first premiere?", "releaseYear"},
	} {
		got, matched := selectAnalysisFields(tc.question, false)
		if !matched || !slices.Equal(got, []string{tc.field}) {
			t.Errorf("%s: got %v, matched=%t; want %s", tc.question, got, matched, tc.field)
		}
	}
}

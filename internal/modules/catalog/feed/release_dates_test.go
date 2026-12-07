package feed

import "testing"

func TestConfirmedEpisodeDatesRequireDayPrecisionAndPublicEvidence(t *testing.T) {
	snapshot := fixture()
	valid := ConfirmedEpisodeDate{Number: 1, Date: "2026-01-01", Reference: "https://example.test/release#episode"}
	snapshot.Titles[0].ConfirmedEpisodeDates = []ConfirmedEpisodeDate{valid}
	if err := snapshot.Validate(clock); err != nil {
		t.Fatalf("valid calendar release date: %v", err)
	}

	for _, test := range []struct {
		name string
		date ConfirmedEpisodeDate
	}{
		{"future date", ConfirmedEpisodeDate{1, "2026-01-02", valid.Reference}},
		{"timestamp", ConfirmedEpisodeDate{1, "2026-01-01T10:00:00Z", valid.Reference}},
		{"unknown date", ConfirmedEpisodeDate{1, "", valid.Reference}},
		{"invalid date", ConfirmedEpisodeDate{1, "2025-02-29", valid.Reference}},
		{"outside title total", ConfirmedEpisodeDate{13, valid.Date, valid.Reference}},
		{"credentials in link", ConfirmedEpisodeDate{1, valid.Date, "https://name:password@example.test/release"}},
		{"query token", ConfirmedEpisodeDate{1, valid.Date, "https://example.test/release?token=synthetic"}},
		{"insecure link", ConfirmedEpisodeDate{1, valid.Date, "http://example.test/release"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot.Titles[0].ConfirmedEpisodeDates = []ConfirmedEpisodeDate{test.date}
			if err := snapshot.Validate(clock); err == nil {
				t.Fatal("invalid episode date accepted")
			}
		})
	}
	snapshot.Titles[0].ConfirmedEpisodeDates = []ConfirmedEpisodeDate{valid, valid}
	if err := snapshot.Validate(clock); err == nil {
		t.Fatal("duplicate episode date accepted")
	}
}

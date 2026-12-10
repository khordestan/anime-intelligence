package feed

import (
	"strings"
	"testing"
	"time"
)

func TestPremierePlanRequiresAnAnnouncedTitleAndCleanCitation(t *testing.T) {
	input := `{"version":1,"provider":"reviewed-test","observedAt":"2026-12-09T12:00:00Z","titles":[{"externalId":"season","title":"Synthetic Season","mediaType":"TV","status":"ANNOUNCED","releaseYear":2027,"premierePlan":{"period":"2027-10","reference":"https://publisher.example.com/announcement"}}]}`
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	out, err := Decode(strings.NewReader(input), now)
	if err != nil || out.Titles[0].PremierePlan == nil || out.Titles[0].PremierePlan.Period != "2027-10" {
		t.Fatalf("valid month precision was rejected: %v", err)
	}
	yearInput := strings.Replace(input, "2027-10", "2027", 1)
	yearPlan, err := Decode(strings.NewReader(yearInput), now)
	if err != nil || len(yearPlan.Titles) != 1 || yearPlan.Titles[0].PremierePlan == nil ||
		yearPlan.Titles[0].PremierePlan.Period != "2027" {
		t.Fatalf("valid year precision was rejected or padded: %v", err)
	}

	for old, replacement := range map[string]string{
		"ANNOUNCED":        "RELEASING",
		"2027-10":          "2028-10",
		"10\",\"reference": "10-01T00:00:00Z\",\"reference",
		"/announcement":    "/announcement?token=synthetic",
	} {
		if _, err := Decode(strings.NewReader(strings.Replace(input, old, replacement, 1)), now); err == nil {
			t.Fatalf("accepted unsafe or contradictory published plan for %s", old)
		}
	}
}

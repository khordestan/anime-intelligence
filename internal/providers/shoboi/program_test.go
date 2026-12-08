package shoboi

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func xmlResponse(code int, rows ...string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><ProgLookupResponse><ProgItems>%s</ProgItems><Result><Code>%d</Code><Message/></Result></ProgLookupResponse>`, strings.Join(rows, ""), code)
}

func row(pid, tid, channel, count, revision, flag, deleted int, start string) string {
	t, err := time.Parse(programTime, start)
	end := start
	if err == nil {
		end = t.Add(30 * time.Minute).Format(programTime)
	}
	return fmt.Sprintf(`<ProgItem id="%d"><PID>%d</PID><TID>%d</TID><ChID>%d</ChID><Count>%d</Count><Revision>%d</Revision><Flag>%d</Flag><Deleted>%d</Deleted><Warn>1</Warn><StTime>%s</StTime><EdTime>%s</EdTime></ProgItem>`, pid, pid, tid, channel, count, revision, flag, deleted, start, end)
}

var observed = time.Date(2026, 1, 21, 0, 0, 0, 0, time.UTC)
var mapping = Review{TitleID: 99000, ChannelID: 900, Title: "Synthetic installment", Season: 2, First: 29, Last: 38}

func TestConvertKeepsOnlyReviewedEpisodeSchedules(t *testing.T) {
	newTime := "2026-01-21 00:01:00"
	in := xmlResponse(200,
		row(9, 99000, 900, 29, 1, 2, 0, "2026-01-20 23:59:00"),
		row(2, 99000, 800, 29, 1, 2, 0, "2026-01-20 21:00:00"),
		row(3, 99001, 900, 29, 1, 2, 0, "2026-01-20 21:30:00"),
		row(4, 99000, 900, 30, 1, 8, 0, "2026-01-24 23:00:00"),
		row(5, 99000, 900, 31, 1, 1, 0, "2026-01-24 23:00:00"),
		row(6, 99000, 900, 32, 1, 0, 0, "2026-01-24 23:00:00"),
		row(6, 99000, 900, 32, 2, 0, 1, "2026-01-24 23:00:00"),
		row(9, 99000, 900, 29, 2, 2, 0, newTime),
		row(10, 99000, 900, 36, 1, 0, 0, "2026-02-01 01:00:00"),
		row(11, 99000, 900, 0, 1, 0, 0, "2026-01-21 10:00:00"),
		row(12, 99000, 900, 38, 1, 4, 0, "2026-01-24 23:00:00"),
	)
	out, err := Convert(strings.NewReader(in), mapping, observed, observed)
	if err != nil || len(out.Titles) != 1 {
		t.Fatalf("conversion: %+v %v", out, err)
	}
	title := out.Titles[0]
	if out.Provider != Provider || title.ExternalID != "99000" || title.SeasonNumber != 2 || len(title.Episodes) != 2 ||
		title.Episodes[0].Number != 1 || title.Episodes[1].Number != 10 || !ScheduleOnly(out) {
		t.Fatalf("incorrect canonical scope or episodes: %+v", title)
	}
	for i, want := range []string{"2026-01-20T15:01:00Z", "2026-01-24T14:00:00Z"} {
		if got := title.Episodes[i].ScheduledAt.Format(time.RFC3339); got != want {
			t.Fatalf("time: %s vs %s", got, want)
		}
	}
}

func TestConvertFailsClosedOnAmbiguousOrUnsuccessfulData(t *testing.T) {
	a := row(1, 99000, 900, 29, 1, 2, 0, "2026-01-20 23:00:00")
	changed := "2026-01-20 22:00:00"
	for name, payload := range map[string]string{
		"error code":          xmlResponse(400, a),
		"missing result":      strings.Replace(xmlResponse(200, a), "<Result><Code>200</Code><Message/></Result>", "", 1),
		"duplicate field":     xmlResponse(200, strings.Replace(a, "<Count>29</Count>", "<Count>30</Count><Count>29</Count>", 1)),
		"malformed time":      xmlResponse(200, row(1, 99000, 900, 29, 1, 0, 0, "2026-01-20 25:00:00")),
		"same revision":       xmlResponse(200, a, row(1, 99000, 900, 29, 1, 2, 0, changed)),
		"separate broadcasts": xmlResponse(200, a, row(2, 99000, 900, 29, 2, 2, 0, changed)),
		"moved channel":       xmlResponse(200, a, row(1, 99000, 800, 29, 2, 2, 0, changed)),
		"trailing document":   xmlResponse(200, a) + "<unexpected/>",
		"capped response":     xmlResponse(200, strings.Repeat(a, programCap)),
		"oversized response":  strings.Repeat("x", maxProgramBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Convert(strings.NewReader(payload), mapping, observed, observed); err == nil {
				t.Fatal("accepted uncertain response")
			}
		})
	}
	noOffset := mapping
	noOffset.First = 0
	if _, err := Convert(strings.NewReader(xmlResponse(200, a)), noOffset, observed, observed); err == nil {
		t.Fatal("guessed missing episode offset")
	}
}

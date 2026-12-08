// Package shoboi converts reviewed offline Japanese broadcast schedule data.
package shoboi

import (
	"bytes"
	"encoding/xml"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const Provider = "shoboi"

const (
	maxProgramBytes = 2 << 20
	programCap      = 5000
	programTime     = "2006-01-02 15:04:05"
	// Only the documented new/final bits are admissible. In particular,
	// note/special and repeat flags do not describe an eligible premiere.
	regularFlags = 0x02 | 0x04
)

var japan = time.FixedZone("JST", 9*60*60)

// Review identifies one exact title and channel, with reviewed inclusive
// source episode bounds. The first source episode maps to season episode one.
type Review struct {
	TitleID, ChannelID int
	Title              string
	Season, Part       int32
	First, Last        int
}

type programs struct {
	XMLName xml.Name       `xml:"ProgLookupResponse"`
	Results []result       `xml:"Result"`
	Items   []programItems `xml:"ProgItems"`
}

type result struct {
	Codes []int `xml:"Code"`
}
type programItems struct {
	Rows []program `xml:"ProgItem"`
}

// Keep field multiplicity so duplicate timing/revision values cannot silently
// win by document order. Other provider fields, including prose, are ignored.
type program struct {
	ID       string   `xml:"id,attr"`
	PID      []int    `xml:"PID"`
	TID      []int    `xml:"TID"`
	Channel  []int    `xml:"ChID"`
	Revision []int    `xml:"Revision"`
	Flag     []int    `xml:"Flag"`
	Deleted  []int    `xml:"Deleted"`
	Count    []string `xml:"Count"`
	Start    []string `xml:"StTime"`
	End      []string `xml:"EdTime"`
}

func positive(n int) bool { return n > 0 && n <= 2147483647 }
func date(value string) (time.Time, bool) {
	t, err := time.ParseInLocation(programTime, value, japan)
	return t.UTC(), err == nil && t.Year() >= 1990 && t.Format(programTime) == value
}

type observedProgram struct {
	revision  int
	episode   int
	scheduled time.Time
}

// Convert accepts one bounded ProgLookup response and returns predictions only.
// It makes no requests, changes no database state and does not infer a release
// when a scheduled time is in the past.
func Convert(r io.Reader, review Review, observedAt, now time.Time) (feed.Snapshot, error) {
	fail := func() (feed.Snapshot, error) { return feed.Snapshot{}, feed.ErrInvalid }
	if !positive(review.TitleID) || !positive(review.ChannelID) || review.Season < 1 || review.Part < 0 ||
		review.First < 1 || review.Last < review.First || review.Last > 100000 ||
		observedAt.IsZero() || observedAt.After(now) {
		return fail()
	}

	payload, err := io.ReadAll(io.LimitReader(r, maxProgramBytes+1))
	if err != nil || len(payload) > maxProgramBytes {
		return fail()
	}
	d := xml.NewDecoder(bytes.NewReader(payload))
	var data programs
	if d.Decode(&data) != nil || data.XMLName.Space != "" || len(data.Results) != 1 ||
		len(data.Results[0].Codes) != 1 || data.Results[0].Codes[0] != 200 ||
		len(data.Items) != 1 || len(data.Items[0].Rows) >= programCap {
		return fail()
	}
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail()
		}
		if c, ok := token.(xml.CharData); !ok || len(bytes.TrimSpace(c)) != 0 {
			return fail()
		}
	}

	latest := map[int]observedProgram{}
	conflicts := map[int]bool{}
	scopes := map[int][2]int{}
	for _, row := range data.Items[0].Rows {
		if len(row.TID) != 1 || len(row.Channel) != 1 || !positive(row.TID[0]) || !positive(row.Channel[0]) ||
			len(row.PID) != 1 || !positive(row.PID[0]) || row.ID != strconv.Itoa(row.PID[0]) {
			return fail()
		}
		pid := row.PID[0]
		scope := [2]int{row.TID[0], row.Channel[0]}
		if prior, ok := scopes[pid]; ok && prior != scope {
			return fail()
		}
		scopes[pid] = scope
		if row.TID[0] != review.TitleID || row.Channel[0] != review.ChannelID {
			continue
		}
		if len(row.Revision) != 1 || row.Revision[0] < 0 ||
			len(row.Deleted) != 1 || (row.Deleted[0] != 0 && row.Deleted[0] != 1) ||
			len(row.Flag) != 1 || row.Flag[0] < 0 || len(row.Count) > 1 {
			return fail()
		}
		item := observedProgram{revision: row.Revision[0]}
		if row.Deleted[0] == 0 && row.Flag[0]&^regularFlags == 0 && len(row.Count) == 1 {
			raw := strings.TrimSpace(row.Count[0])
			n, err := strconv.Atoi(raw)
			if err == nil && raw == strconv.Itoa(n) && n >= review.First && n <= review.Last {
				if len(row.Start) != 1 || len(row.End) != 1 {
					return fail()
				}
				start, startOK := date(row.Start[0])
				end, endOK := date(row.End[0])
				if !startOK || !endOK || !end.After(start) || end.Sub(start) > 3*time.Hour {
					return fail()
				}
				if !start.After(observedAt.Add(7 * 24 * time.Hour)) {
					item.episode, item.scheduled = n-review.First+1, start
				}
			}
		}

		prior, ok := latest[pid]
		if ok && prior.revision == item.revision && prior != item {
			conflicts[pid] = true
		}
		if !ok || prior.revision < item.revision {
			latest[pid] = item
			delete(conflicts, pid)
		}
	}

	if len(conflicts) != 0 {
		return fail()
	}
	predictions := map[int]time.Time{}
	for _, row := range latest {
		if row.episode == 0 {
			continue
		}
		if previous, ok := predictions[row.episode]; ok && !previous.Equal(row.scheduled) {
			return fail()
		}
		predictions[row.episode] = row.scheduled
	}
	if len(predictions) == 0 {
		return fail()
	}
	title := feed.Title{
		ExternalID: strconv.Itoa(review.TitleID), Title: strings.TrimSpace(review.Title),
		SeasonNumber: review.Season, PartNumber: review.Part, MediaType: "UNKNOWN", Status: "UNKNOWN",
	}
	for number, scheduled := range predictions {
		title.Episodes = append(title.Episodes, feed.Episode{Number: number, Track: "UNKNOWN", ScheduledAt: &scheduled})
	}
	slices.SortFunc(title.Episodes, func(a, b feed.Episode) int { return a.Number - b.Number })
	out := feed.Snapshot{Version: 1, Provider: Provider, ObservedAt: observedAt.UTC(), Titles: []feed.Title{title}}
	if out.Validate(now) != nil {
		return fail()
	}
	return out, nil
}

// ScheduleOnly refuses hand-edited release claims made under this provider ID.
func ScheduleOnly(s feed.Snapshot) bool {
	for _, title := range s.Titles {
		if len(title.ConfirmedEpisodeDates) != 0 || len(title.Episodes) == 0 {
			return false
		}
		for _, episode := range title.Episodes {
			if episode.Track != "UNKNOWN" || episode.ScheduledAt == nil || episode.ReleasedAt != nil {
				return false
			}
		}
	}
	return len(s.Titles) != 0
}

package intelligence

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

type DiscoveryReviewPacket struct {
	Version      int                   `json:"version"`
	PacketSHA256 string                `json:"packetSha256,omitempty"`
	Cases        []DiscoveryReviewCase `json:"cases"`
}

type DiscoveryReviewCase struct {
	ID         string                `json:"id"`
	Candidates []DiscoveryReviewWork `json:"candidates"`
}

type DiscoveryReviewWork struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// PrepareDiscoveryReview freezes the non-excluded public candidate identities
// before relevance judgments. Never use rank, feature evidence, or known
// library features to decide whether a work is seen or where it appears.
func PrepareDiscoveryReview(suite DiscoveryEvaluationSuite) (DiscoveryReviewPacket, error) {
	if suite.Version != 1 || suite.CatalogJudgmentScope != "catalog" || len(suite.Cases) < 1 || len(suite.Cases) > 100 {
		return DiscoveryReviewPacket{}, errors.New("review-packet expects a v1 catalog-scope suite with 1–100 unjudged cases")
	}
	return prepareReviewPacket(suite.Cases, "discovery-review-v1", false)
}

// Digest separation also prevents scoring Personal Match with a Discovery
// receipt even for a packet whose public rows happen to have identical order.
func prepareReviewPacket(cases []DiscoveryEvaluationCase, domain string, bindDomain bool) (DiscoveryReviewPacket, error) {
	packet := DiscoveryReviewPacket{Version: 1, Cases: make([]DiscoveryReviewCase, 0, len(cases))}
	seenCases := make(map[string]bool, len(cases))
	titles := make(map[string]string)
	for i, item := range cases {
		if !validReviewKey(item.ID) || seenCases[item.ID] || len(item.Relevant)+len(item.Irrelevant) != 0 ||
			len(item.Candidates) < 1 || len(item.Candidates) > 2000 {
			return DiscoveryReviewPacket{}, fmt.Errorf("case %d: expected distinct unjudged case with 1–2000 candidates", i+1)
		}
		seenCases[item.ID] = true
		current := DiscoveryReviewCase{ID: item.ID}
		seenWorks := make(map[string]bool, len(item.Candidates))
		digests := make(map[string][sha256.Size]byte, len(item.Candidates))
		for _, candidate := range item.Candidates {
			if !validReviewKey(candidate.ID) || seenWorks[candidate.ID] {
				return DiscoveryReviewPacket{}, fmt.Errorf("case %d: invalid or repeated candidate ID", i+1)
			}
			seenWorks[candidate.ID] = true
			if candidate.Excluded {
				continue
			}
			title := candidate.Title
			if len(title) == 0 || len(title) > 512 || strings.TrimSpace(title) != title || strings.IndexFunc(title, unicode.IsControl) != -1 {
				return DiscoveryReviewPacket{}, fmt.Errorf("case %d: an included candidate needs an exact public title", i+1)
			}
			if previous, ok := titles[candidate.ID]; ok && previous != title {
				return DiscoveryReviewPacket{}, fmt.Errorf("case %d: contradictory titles for the same candidate ID", i+1)
			}
			titles[candidate.ID] = title
			current.Candidates = append(current.Candidates, DiscoveryReviewWork{ID: candidate.ID, Title: title})
			digests[candidate.ID] = sha256.Sum256([]byte(domain + "\x00" + item.ID + "\x00" + candidate.ID))
		}
		if len(current.Candidates) == 0 {
			return DiscoveryReviewPacket{}, fmt.Errorf("case %d: no non-excluded work to review", i+1)
		}
		slices.SortFunc(current.Candidates, func(a, b DiscoveryReviewWork) int {
			ha, hb := digests[a.ID], digests[b.ID]
			if order := bytes.Compare(ha[:], hb[:]); order != 0 {
				return order
			}
			return cmp.Compare(a.ID, b.ID)
		})
		packet.Cases = append(packet.Cases, current)
	}
	slices.SortFunc(packet.Cases, func(a, b DiscoveryReviewCase) int { return cmp.Compare(a.ID, b.ID) })
	// Hash the canonical v1 packet with the digest field still omitted.
	// Evidence and rank are not part of this receipt.
	data, err := json.Marshal(packet)
	if err != nil {
		return DiscoveryReviewPacket{}, err
	}
	if bindDomain {
		data = append([]byte(domain+"\x00"), data...)
	}
	digest := sha256.Sum256(data)
	packet.PacketSHA256 = hex.EncodeToString(digest[:])
	return packet, nil
}

func validReviewKey(value string) bool {
	return validDiscoveryFixtureKey(value) && strings.IndexFunc(value, unicode.IsControl) == -1
}

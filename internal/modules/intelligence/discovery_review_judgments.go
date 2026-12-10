package intelligence

import (
	"errors"
	"fmt"
	"slices"
)

type DiscoveryReviewJudgments struct {
	Version      int                           `json:"version"`
	PacketSHA256 string                        `json:"packetSha256"`
	Cases        []DiscoveryReviewCaseJudgment `json:"cases"`
}

type DiscoveryReviewCaseJudgment struct {
	ID         string   `json:"id"`
	Relevant   []string `json:"relevant"`
	Irrelevant []string `json:"irrelevant,omitempty"`
}

// EvaluateDiscoveryReview binds separate judgments to the same exposed case
// and edition identities. The evaluator still decides ranking eligibility.
func EvaluateDiscoveryReview(suite DiscoveryEvaluationSuite, labels DiscoveryReviewJudgments, k int) (DiscoveryEvaluationReport, error) {
	packet, err := PrepareDiscoveryReview(suite)
	if err != nil {
		return DiscoveryEvaluationReport{}, err
	}
	if labels.Version != 1 || labels.PacketSHA256 != packet.PacketSHA256 {
		return DiscoveryEvaluationReport{}, errors.New("judgments must match the v1 review packet digest for this catalog cohort")
	}
	if len(labels.Cases) != len(packet.Cases) {
		return DiscoveryEvaluationReport{}, errors.New("judgments must cover exactly the review packet cases")
	}
	// Copy the case rows before merging, keeping the caller's frozen evaluation
	// input unjudged and available for reruns with another review or evidence.
	suite.Cases = slices.Clone(suite.Cases)
	cases := make(map[string]int, len(suite.Cases))
	for i, item := range suite.Cases {
		cases[item.ID] = i
	}
	for i, label := range labels.Cases {
		index, ok := cases[label.ID]
		if !ok {
			return DiscoveryEvaluationReport{}, fmt.Errorf("unknown or repeated review case at judgment row %d", i+1)
		}
		delete(cases, label.ID)
		suite.Cases[index].Relevant = label.Relevant
		suite.Cases[index].Irrelevant = label.Irrelevant
	}
	report, err := EvaluateDiscovery(suite, k)
	if err != nil {
		return DiscoveryEvaluationReport{}, err
	}
	report.ReviewPacketSHA256 = packet.PacketSHA256
	return report, nil
}

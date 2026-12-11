package intelligence

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const personalMatchReviewDomain = "personal-match-review-v1"

// PreparePersonalMatchReview exports every eligible exact work before ranking
// or retrieval. The identity receipt omits the profile, features, cutoff,
// retrieval cap, and training reactions so the same blind review can score
// evidence changes. Only use synthetic or explicitly approved fixtures.
func PreparePersonalMatchReview(suite EvaluationSuite) (DiscoveryReviewPacket, error) {
	if suite.Version != 1 || len(suite.Cases) < 1 || len(suite.Cases) > 100 {
		return DiscoveryReviewPacket{}, errors.New("review-packet expects a v1 Personal Match suite with 1–100 unjudged cases")
	}
	maxCandidates, err := personalMatchFixtureLimit(suite.CandidateLimit)
	if err != nil {
		return DiscoveryReviewPacket{}, err
	}
	cases := make([]DiscoveryEvaluationCase, 0, len(suite.Cases))
	for i, item := range suite.Cases {
		if len(item.Candidates) > maxCandidates || len(item.Rated) > 1000 {
			return DiscoveryReviewPacket{}, fmt.Errorf("case %d: invalid fixture size", i+1)
		}
		excluded, err := evaluationExclusions(item)
		if err != nil {
			return DiscoveryReviewPacket{}, fmt.Errorf("case %d: %w", i+1, err)
		}
		current := DiscoveryEvaluationCase{
			ID: item.ID, Relevant: item.Relevant, Irrelevant: item.Irrelevant,
			Candidates: make([]DiscoveryCandidate, 0, len(item.Candidates)),
		}
		seen := make(map[string]struct{}, len(item.Candidates))
		for _, candidate := range item.Candidates {
			if strings.TrimSpace(candidate.Title) == "" {
				return DiscoveryReviewPacket{}, fmt.Errorf("case %d: candidate titles must be nonempty", i+1)
			}
			_, skip := excluded[candidate.AnimeID]
			seen[candidate.AnimeID] = struct{}{}
			current.Candidates = append(current.Candidates, DiscoveryCandidate{
				ID: candidate.AnimeID, Title: candidate.Title, Excluded: skip,
			})
		}
		if _, err := evaluationReactions(item.Feedback, seen); err != nil {
			return DiscoveryReviewPacket{}, fmt.Errorf("case %d: %w", i+1, err)
		}
		cases = append(cases, current)
	}
	return prepareReviewPacket(cases, personalMatchReviewDomain, true)
}

// EvaluatePersonalMatchReview joins separate human/editorial judgments to
// exactly the public identities exposed to the reviewer before ranking.
func EvaluatePersonalMatchReview(suite EvaluationSuite, labels DiscoveryReviewJudgments, k int) (EvaluationReport, error) {
	packet, err := PreparePersonalMatchReview(suite)
	if err != nil {
		return EvaluationReport{}, err
	}
	if labels.Version != 1 || labels.PacketSHA256 != packet.PacketSHA256 {
		return EvaluationReport{}, errors.New("judgments must match the v1 Personal Match review packet digest for this catalog cohort")
	}
	if len(labels.Cases) != len(packet.Cases) {
		return EvaluationReport{}, errors.New("judgments must cover exactly the review packet cases")
	}
	suite.Cases = slices.Clone(suite.Cases)
	cases := make(map[string]int, len(suite.Cases))
	for i, item := range suite.Cases {
		cases[item.ID] = i
	}
	for i, label := range labels.Cases {
		index, ok := cases[label.ID]
		if !ok {
			return EvaluationReport{}, fmt.Errorf("unknown or repeated review case at judgment row %d", i+1)
		}
		delete(cases, label.ID)
		suite.Cases[index].Relevant = label.Relevant
		suite.Cases[index].Irrelevant = label.Irrelevant
	}
	report, err := EvaluatePersonalMatch(suite, k)
	if err != nil {
		return EvaluationReport{}, err
	}
	eligible := make(map[string]int, len(packet.Cases))
	for _, current := range packet.Cases {
		eligible[current.ID] = len(current.Candidates)
	}
	for i, item := range suite.Cases {
		count := eligible[item.ID]
		report.Cases[i].JudgmentCoverage.ReviewCohort = &ReviewCohortCoverage{
			Eligible: count, Relevant: len(item.Relevant), Irrelevant: len(item.Irrelevant),
			Unjudged: count - len(item.Relevant) - len(item.Irrelevant),
		}
	}
	report.ReviewPacketSHA256 = packet.PacketSHA256
	return report, nil
}

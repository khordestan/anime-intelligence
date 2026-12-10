package intelligence

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type DiscoveryEvaluationSuite struct {
	Version              int                       `json:"version"`
	CatalogJudgmentScope string                    `json:"judgmentScope,omitempty"`
	Cases                []DiscoveryEvaluationCase `json:"cases"`
}

type DiscoveryEvaluationCase struct {
	ID            string               `json:"id"`
	Feature       string               `json:"feature,omitempty"`
	KnownFeatures []string             `json:"knownFeatures"`
	Candidates    []DiscoveryCandidate `json:"candidates"`
	Relevant      []string             `json:"relevant"`
	Irrelevant    []string             `json:"irrelevant,omitempty"`
}

type DiscoveryCandidate struct {
	ID       string   `json:"id"`
	Title    string   `json:"title,omitempty"`
	Features []string `json:"features"`
	Excluded bool     `json:"excluded,omitempty"`
}

// Counts are candidate-and-case pairs when aggregated across cases.
type DiscoveryJudgmentCoverage struct {
	Eligible           int `json:"eligible"`
	Relevant           int `json:"relevant"`
	Irrelevant         int `json:"irrelevant"`
	CoverageReturned   int `json:"coverageReturned"`
	CoverageUnjudged   int `json:"coverageUnjudged"`
	UnfamiliarReturned int `json:"unfamiliarReturned"`
	UnfamiliarUnjudged int `json:"unfamiliarUnjudged"`
}

func (c *DiscoveryJudgmentCoverage) add(other DiscoveryJudgmentCoverage) {
	c.Eligible += other.Eligible
	c.Relevant += other.Relevant
	c.Irrelevant += other.Irrelevant
	c.CoverageReturned += other.CoverageReturned
	c.CoverageUnjudged += other.CoverageUnjudged
	c.UnfamiliarReturned += other.UnfamiliarReturned
	c.UnfamiliarUnjudged += other.UnfamiliarUnjudged
}

// DiscoveryCatalogCoverage accounts for catalog-level judgments even when a
// title cannot pass the current runtime evidence or optional feature gate.
// Explicitly excluded candidates are never part of this denominator.
type DiscoveryCatalogCoverage struct {
	Candidates                    int `json:"candidates"`
	WithoutEvidence               int `json:"withoutEvidence"`
	Relevant                      int `json:"relevant"`
	Irrelevant                    int `json:"irrelevant"`
	RelevantWithoutEvidence       int `json:"relevantWithoutEvidence"`
	RelevantWithoutFilterEvidence int `json:"relevantWithoutFilterEvidence"`
	RelevantCoverageEligible      int `json:"relevantCoverageEligible"`
	RelevantUnfamiliarEligible    int `json:"relevantUnfamiliarEligible"`
}

func (c *DiscoveryCatalogCoverage) add(other DiscoveryCatalogCoverage) {
	c.Candidates += other.Candidates
	c.WithoutEvidence += other.WithoutEvidence
	c.Relevant += other.Relevant
	c.Irrelevant += other.Irrelevant
	c.RelevantWithoutEvidence += other.RelevantWithoutEvidence
	c.RelevantWithoutFilterEvidence += other.RelevantWithoutFilterEvidence
	c.RelevantCoverageEligible += other.RelevantCoverageEligible
	c.RelevantUnfamiliarEligible += other.RelevantUnfamiliarEligible
}

type discoveryEvidenceGate uint8

const (
	discoveryNoEvidence discoveryEvidenceGate = iota + 1
	discoveryNoFilterEvidence
	discoveryFamiliar
	discoveryNovel
)

func (g discoveryEvidenceGate) rankable() bool {
	return g == discoveryFamiliar || g == discoveryNovel
}

type DiscoveryEvaluationResult struct {
	CatalogCoverage                  *DiscoveryCatalogCoverage `json:"catalogCoverage,omitempty"`
	RelevantWithoutEvidenceIDs       []string                  `json:"relevantWithoutEvidenceIds,omitempty"`
	RelevantWithoutFilterEvidenceIDs []string                  `json:"relevantWithoutFilterEvidenceIds,omitempty"`
	JudgmentCoverage                 DiscoveryJudgmentCoverage `json:"judgmentCoverage"`
	ID                               string                    `json:"id"`
	Coverage                         RankingMetrics            `json:"coverage"`
	Unfamiliar                       RankingMetrics            `json:"unfamiliar"`
	CoverageUnjudged                 int                       `json:"coverageUnjudged"`
	UnfamiliarUnjudged               int                       `json:"unfamiliarUnjudged"`
	ReviewCandidateIDs               []string                  `json:"reviewCandidateIds,omitempty"`
}

type DiscoveryEvaluationReport struct {
	ReviewPacketSHA256   string                              `json:"reviewPacketSha256,omitempty"`
	CatalogCoverage      *DiscoveryCatalogCoverage           `json:"catalogCoverage,omitempty"`
	CatalogJudgmentScope string                              `json:"judgmentScope,omitempty"`
	JudgmentCoverage     DiscoveryJudgmentCoverage           `json:"judgmentCoverage"`
	K                    int                                 `json:"k"`
	Cases                []DiscoveryEvaluationResult         `json:"cases"`
	Coverage             RankingMetrics                      `json:"coverageMean"`
	Unfamiliar           RankingMetrics                      `json:"unfamiliarMean"`
	ByLibraryEvidence    map[string]DiscoveryEvaluationGroup `json:"byLibraryEvidence"`
}

type DiscoveryEvaluationGroup struct {
	CatalogCoverage  *DiscoveryCatalogCoverage `json:"catalogCoverage,omitempty"`
	JudgmentCoverage DiscoveryJudgmentCoverage `json:"judgmentCoverage"`
	CaseCount        int                       `json:"caseCount"`
	Coverage         RankingMetrics            `json:"coverageMean"`
	Unfamiliar       RankingMetrics            `json:"unfamiliarMean"`
}

// EvaluateDiscovery compares the runtime ordering rules on independently judged
// fixtures. The caller supplies latest eligible positive evidence for each title.
func EvaluateDiscovery(suite DiscoveryEvaluationSuite, k int) (DiscoveryEvaluationReport, error) {
	if suite.Version != 1 || len(suite.Cases) < 1 || len(suite.Cases) > 100 || k < 1 || k > 100 {
		return DiscoveryEvaluationReport{}, errors.New("expected a v1 suite with 1–100 cases and k between 1 and 100")
	}
	catalog := suite.CatalogJudgmentScope == "catalog"
	if suite.CatalogJudgmentScope != "" && !catalog {
		return DiscoveryEvaluationReport{}, errors.New("judgmentScope must be omitted or catalog")
	}
	result := DiscoveryEvaluationReport{K: k, CatalogJudgmentScope: suite.CatalogJudgmentScope, ByLibraryEvidence: make(map[string]DiscoveryEvaluationGroup, 2)}
	if catalog {
		result.CatalogCoverage = &DiscoveryCatalogCoverage{}
	}
	seen := make(map[string]bool, len(suite.Cases))
	for index, item := range suite.Cases {
		if seen[item.ID] || !validDiscoveryFixtureKey(item.ID) {
			return DiscoveryEvaluationReport{}, fmt.Errorf("invalid case identifier at case %d", index+1)
		}
		seen[item.ID] = true
		evaluation, err := evaluateDiscoveryCase(item, k, catalog)
		if err != nil {
			return DiscoveryEvaluationReport{}, fmt.Errorf("case %d: %w", index+1, err)
		}
		result.Cases = append(result.Cases, evaluation)
		result.JudgmentCoverage.add(evaluation.JudgmentCoverage)
		result.Coverage.add(evaluation.Coverage)
		result.Unfamiliar.add(evaluation.Unfamiliar)

		groupKey := "withoutKnownFeatures"
		if len(item.KnownFeatures) > 0 {
			groupKey = "withKnownFeatures"
		}
		group := result.ByLibraryEvidence[groupKey]
		group.CaseCount++
		if catalog {
			result.CatalogCoverage.add(*evaluation.CatalogCoverage)
			if group.CatalogCoverage == nil {
				group.CatalogCoverage = &DiscoveryCatalogCoverage{}
			}
			group.CatalogCoverage.add(*evaluation.CatalogCoverage)
		}
		group.JudgmentCoverage.add(evaluation.JudgmentCoverage)
		group.Coverage.add(evaluation.Coverage)
		group.Unfamiliar.add(evaluation.Unfamiliar)
		result.ByLibraryEvidence[groupKey] = group
	}
	result.Coverage.divide(float64(len(result.Cases)))
	result.Unfamiliar.divide(float64(len(result.Cases)))
	for key, group := range result.ByLibraryEvidence {
		group.Coverage.divide(float64(group.CaseCount))
		group.Unfamiliar.divide(float64(group.CaseCount))
		result.ByLibraryEvidence[key] = group
	}
	return result, nil
}

type discoveryRank struct {
	id    string
	count int
}

func evaluateDiscoveryCase(item DiscoveryEvaluationCase, k int, catalog bool) (DiscoveryEvaluationResult, error) {
	if len(item.Candidates) > 2000 || len(item.KnownFeatures) > 256 ||
		(item.Feature != "" && !validDiscoveryFixtureKey(item.Feature)) {
		return DiscoveryEvaluationResult{}, errors.New("invalid candidates or feature filter")
	}
	known := make(map[string]bool, len(item.KnownFeatures))
	for _, feature := range item.KnownFeatures {
		if !validDiscoveryFixtureKey(feature) || known[feature] {
			return DiscoveryEvaluationResult{}, errors.New("invalid or repeated known feature")
		}
		known[feature] = true
	}
	seen := make(map[string]bool, len(item.Candidates))
	gates := make(map[string]discoveryEvidenceGate, len(item.Candidates))
	withoutEvidence := 0
	var coverage, unfamiliar []discoveryRank
	for _, candidate := range item.Candidates {
		if !validDiscoveryFixtureKey(candidate.ID) || seen[candidate.ID] || len(candidate.Features) > 256 {
			return DiscoveryEvaluationResult{}, errors.New("invalid or repeated candidate")
		}
		seen[candidate.ID] = true
		features := make(map[string]bool, len(candidate.Features))
		novel := 0
		for _, feature := range candidate.Features {
			if !validDiscoveryFixtureKey(feature) || features[feature] {
				return DiscoveryEvaluationResult{}, errors.New("invalid or repeated candidate feature")
			}
			features[feature] = true
			if !known[feature] {
				novel++
			}
		}
		switch {
		case candidate.Excluded:
			continue
		case len(features) == 0:
			gates[candidate.ID] = discoveryNoEvidence
			withoutEvidence++
			continue
		case item.Feature != "" && !features[item.Feature]:
			gates[candidate.ID] = discoveryNoFilterEvidence
			continue
		}
		gates[candidate.ID] = discoveryFamiliar
		coverage = append(coverage, discoveryRank{candidate.ID, len(features)})
		if novel > 0 {
			gates[candidate.ID] = discoveryNovel
			unfamiliar = append(unfamiliar, discoveryRank{candidate.ID, novel})
		}
	}
	judgable := func(id string) bool {
		gate := gates[id]
		return gate.rankable() || catalog && gate != 0
	}
	relevant := make(map[string]struct{}, len(item.Relevant))
	result := DiscoveryEvaluationResult{ID: item.ID}
	var catalogCoverage DiscoveryCatalogCoverage
	eligibleRelevant := 0
	for _, id := range item.Relevant {
		_, duplicate := relevant[id]
		if !judgable(id) || duplicate {
			if catalog {
				return DiscoveryEvaluationResult{}, errors.New("relevant judgments must identify distinct non-excluded catalog candidates")
			}
			return DiscoveryEvaluationResult{}, errors.New("relevant judgments must identify distinct eligible candidates")
		}
		relevant[id] = struct{}{}
		switch gates[id] {
		case discoveryNoEvidence:
			result.RelevantWithoutEvidenceIDs = append(result.RelevantWithoutEvidenceIDs, id)
		case discoveryNoFilterEvidence:
			result.RelevantWithoutFilterEvidenceIDs = append(result.RelevantWithoutFilterEvidenceIDs, id)
		case discoveryFamiliar, discoveryNovel:
			eligibleRelevant++
			if gates[id] == discoveryNovel {
				catalogCoverage.RelevantUnfamiliarEligible++
			}
		}
	}
	if len(relevant) == 0 {
		return DiscoveryEvaluationResult{}, errors.New("at least one relevant judgment is required")
	}
	irrelevant := make(map[string]bool, len(item.Irrelevant))
	eligibleIrrelevant := 0
	for _, id := range item.Irrelevant {
		if _, positive := relevant[id]; !judgable(id) || positive || irrelevant[id] {
			if catalog {
				return DiscoveryEvaluationResult{}, errors.New("irrelevant judgments must identify distinct non-excluded catalog candidates without a relevant judgment")
			}
			return DiscoveryEvaluationResult{}, errors.New("irrelevant judgments must identify distinct eligible candidates without a relevant judgment")
		}
		irrelevant[id] = true
		if gates[id].rankable() {
			eligibleIrrelevant++
		}
	}
	if catalog {
		slices.Sort(result.RelevantWithoutEvidenceIDs)
		slices.Sort(result.RelevantWithoutFilterEvidenceIDs)
		catalogCoverage.Candidates = len(gates)
		catalogCoverage.WithoutEvidence = withoutEvidence
		catalogCoverage.Relevant = len(relevant)
		catalogCoverage.Irrelevant = len(irrelevant)
		catalogCoverage.RelevantCoverageEligible = eligibleRelevant
		catalogCoverage.RelevantWithoutEvidence = len(result.RelevantWithoutEvidenceIDs)
		catalogCoverage.RelevantWithoutFilterEvidence = len(result.RelevantWithoutFilterEvidenceIDs)
		result.CatalogCoverage = &catalogCoverage
	}
	needsReview := make(map[string]bool)
	unjudged := func(ids []string) int {
		count := 0
		for _, id := range ids {
			if _, positive := relevant[id]; !positive && !irrelevant[id] {
				count++
				needsReview[id] = true
			}
		}
		return count
	}
	coverageIDs, unfamiliarIDs := discoveryRankedIDs(coverage, k), discoveryRankedIDs(unfamiliar, k)
	coverageUnjudged, unfamiliarUnjudged := unjudged(coverageIDs), unjudged(unfamiliarIDs)
	reviewIDs := make([]string, 0, len(needsReview))
	for id := range needsReview {
		reviewIDs = append(reviewIDs, id)
	}
	slices.Sort(reviewIDs)
	result.JudgmentCoverage = DiscoveryJudgmentCoverage{
		Eligible: len(coverage), Relevant: eligibleRelevant, Irrelevant: eligibleIrrelevant,
		CoverageReturned: len(coverageIDs), CoverageUnjudged: coverageUnjudged,
		UnfamiliarReturned: len(unfamiliarIDs), UnfamiliarUnjudged: unfamiliarUnjudged,
	}
	result.Coverage = rankingMetrics(coverageIDs, relevant, k)
	result.Unfamiliar = rankingMetrics(unfamiliarIDs, relevant, k)
	result.CoverageUnjudged = coverageUnjudged
	result.UnfamiliarUnjudged = unfamiliarUnjudged
	result.ReviewCandidateIDs = reviewIDs
	return result, nil
}

func discoveryRankedIDs(ranking []discoveryRank, k int) []string {
	slices.SortFunc(ranking, func(a, b discoveryRank) int {
		if a.count != b.count {
			return cmp.Compare(b.count, a.count)
		}
		return cmp.Compare(a.id, b.id)
	})
	ranking = ranking[:min(len(ranking), k)]
	ids := make([]string, len(ranking))
	for i, item := range ranking {
		ids[i] = item.id
	}
	return ids
}

func validDiscoveryFixtureKey(value string) bool {
	return len(value) > 0 && len(value) <= 128 && strings.TrimSpace(value) == value
}

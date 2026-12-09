package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type SelectorEvaluationSuite struct {
	Version int                `json:"version"`
	Cases   []SelectorJudgment `json:"cases"`
}

type SelectorJudgment struct {
	ID             string                `json:"id"`
	Question       string                `json:"question"`
	ExpectedFields []string              `json:"expectedFields"`
	ReleaseScope   *analysisReleaseScope `json:"releaseScope,omitempty"`
	ModelFields    *[]string             `json:"modelFields,omitempty"`
}

type SelectorCaseResult struct {
	ID                      string                   `json:"id"`
	Deterministic           bool                     `json:"deterministicExact"`
	Model                   *bool                    `json:"modelExact,omitempty"`
	InvalidModel            bool                     `json:"invalidModel,omitempty"`
	DeterministicDifference *SelectorTopicDifference `json:"deterministicDifference,omitempty"`
	ModelDifference         *SelectorTopicDifference `json:"modelDifference,omitempty"`
}

// SelectorTopicDifference contains only recognized topic identifiers.
type SelectorTopicDifference struct {
	Missing    []string `json:"missing,omitempty"`
	Unexpected []string `json:"unexpected,omitempty"`
}

func selectorTopicDifference(expected, selected []string) *SelectorTopicDifference {
	difference := &SelectorTopicDifference{}
	for _, topic := range expected {
		if !slices.Contains(selected, topic) {
			difference.Missing = append(difference.Missing, topic)
		}
	}
	for _, topic := range selected {
		if !slices.Contains(expected, topic) {
			difference.Unexpected = append(difference.Unexpected, topic)
		}
	}
	return difference
}

type SelectorSummary struct {
	Cases                int     `json:"cases"`
	Exact                int     `json:"exact"`
	Abstained            int     `json:"abstained"`
	UnsupportedCases     int     `json:"unsupportedCases"`
	CorrectAbstentions   int     `json:"correctAbstentions"`
	MissedSupportedCases int     `json:"missedSupportedCases"`
	Invalid              int     `json:"invalid"`
	MeanPrecision        float64 `json:"meanPrecision"`
	MeanRecall           float64 `json:"meanRecall"`
}

type SelectorPairedOutcomes struct {
	BothExact         int `json:"bothExact"`
	DeterministicOnly int `json:"deterministicOnly"`
	ModelOnly         int `json:"modelOnly"`
	NeitherExact      int `json:"neitherExact"`
}

type SelectorScopeCoverage struct {
	Supported         int `json:"supported"`
	Unsupported       int `json:"unsupported"`
	PairedSupported   int `json:"pairedSupported"`
	PairedUnsupported int `json:"pairedUnsupported"`
	InvalidModel      int `json:"invalidModel"`
}

type SelectorEvaluationCoverage struct {
	Unscoped     SelectorScopeCoverage `json:"unscoped"`
	Episode      SelectorScopeCoverage `json:"episode"`
	Track        SelectorScopeCoverage `json:"track"`
	EpisodeTrack SelectorScopeCoverage `json:"episodeTrack"`
}

func (c *SelectorEvaluationCoverage) add(scope analysisReleaseScope, supported bool, result SelectorCaseResult) {
	bucket := &c.Unscoped
	switch {
	case scope.EpisodeNumber != nil && scope.Track != "":
		bucket = &c.EpisodeTrack
	case scope.EpisodeNumber != nil:
		bucket = &c.Episode
	case scope.Track != "":
		bucket = &c.Track
	}
	if supported {
		bucket.Supported++
		if result.Model != nil {
			bucket.PairedSupported++
		}
	} else {
		bucket.Unsupported++
		if result.Model != nil {
			bucket.PairedUnsupported++
		}
	}
	if result.InvalidModel {
		bucket.InvalidModel++
	}
}

type SelectorEvaluationReport struct {
	Coverage            SelectorEvaluationCoverage `json:"coverage"`
	Deterministic       SelectorSummary            `json:"deterministic"`
	Model               *SelectorSummary           `json:"model,omitempty"`
	PairedOutcomes      *SelectorPairedOutcomes    `json:"pairedOutcomes,omitempty"`
	PairedDeterministic *SelectorSummary           `json:"pairedDeterministic,omitempty"`
	Cases               []SelectorCaseResult       `json:"cases"`
}

// EvaluateTopicSelector compares deterministic topics and optional recorded model
// output with reviewed field sets. It never contacts a model provider.
func EvaluateTopicSelector(suite SelectorEvaluationSuite) (SelectorEvaluationReport, error) {
	if suite.Version != 1 || len(suite.Cases) == 0 || len(suite.Cases) > 1000 {
		return SelectorEvaluationReport{}, errors.New("expected a v1 selector suite with 1–1000 cases")
	}
	seen := map[string]bool{}
	var report SelectorEvaluationReport
	for i, item := range suite.Cases {
		if strings.TrimSpace(item.ID) == "" || len(item.ID) > 128 || seen[item.ID] ||
			strings.TrimSpace(item.Question) == "" || len(item.Question) > 400 || !utf8.ValidString(item.Question) ||
			item.ExpectedFields == nil {
			return SelectorEvaluationReport{}, fmt.Errorf("invalid judgment at case %d", i+1)
		}
		seen[item.ID] = true
		var scope analysisReleaseScope
		if item.ReleaseScope != nil {
			scope = *item.ReleaseScope
			if !scope.valid() || !scope.active() {
				return SelectorEvaluationReport{}, fmt.Errorf("invalid release scope at case %d", i+1)
			}
		}
		allowed := allowedAnalysisFields(scope)
		expected, matched, valid := validateSelectedFields(allowedDeterministicAnalysisFields(scope), item.ExpectedFields)
		if !valid {
			return SelectorEvaluationReport{}, fmt.Errorf("unknown or duplicate expected field at case %d", i+1)
		}
		if !matched {
			expected = nil
		}
		deterministic, matched := selectScopedAnalysisFields(item.Question, scope, allowed)
		if !matched {
			deterministic = nil
		}
		result := SelectorCaseResult{ID: item.ID, Deterministic: report.Deterministic.add(expected, deterministic, true)}
		if !result.Deterministic {
			result.DeterministicDifference = selectorTopicDifference(expected, deterministic)
		}
		if item.ModelFields != nil {
			if report.Model == nil {
				report.Model = &SelectorSummary{}
				report.PairedDeterministic = &SelectorSummary{}
				report.PairedOutcomes = &SelectorPairedOutcomes{}
			}
			report.PairedDeterministic.add(expected, deterministic, true)
			got, matched, valid := validateSelectedFields(allowed, *item.ModelFields)
			if !matched {
				got = nil
			}
			exact := report.Model.add(expected, got, valid)
			result.Model = &exact
			result.InvalidModel = !valid
			if valid && !exact {
				result.ModelDifference = selectorTopicDifference(expected, got)
			}
			switch {
			case result.Deterministic && exact:
				report.PairedOutcomes.BothExact++
			case result.Deterministic:
				report.PairedOutcomes.DeterministicOnly++
			case exact:
				report.PairedOutcomes.ModelOnly++
			default:
				report.PairedOutcomes.NeitherExact++
			}
		}
		report.Coverage.add(scope, len(expected) > 0, result)
		report.Cases = append(report.Cases, result)
	}
	report.Deterministic.finish()
	if report.Model != nil {
		report.Model.finish()
		report.PairedDeterministic.finish()
	}
	return report, nil
}

func (s *SelectorSummary) add(expected, selected []string, valid bool) bool {
	s.Cases++
	if len(expected) == 0 {
		s.UnsupportedCases++
	}
	if !valid {
		s.Invalid++
		return false
	}
	if len(selected) == 0 {
		s.Abstained++
		if len(expected) == 0 {
			s.CorrectAbstentions++
		} else {
			s.MissedSupportedCases++
		}
	}
	exact := slices.Equal(expected, selected)
	if exact {
		s.Exact++
		s.MeanPrecision++
		s.MeanRecall++
		return true
	}
	overlap := 0
	for _, field := range selected {
		if slices.Contains(expected, field) {
			overlap++
		}
	}
	if len(selected) > 0 {
		s.MeanPrecision += float64(overlap) / float64(len(selected))
	}
	if len(expected) > 0 {
		s.MeanRecall += float64(overlap) / float64(len(expected))
	}
	return false
}

func (s *SelectorSummary) finish() {
	s.MeanPrecision /= float64(s.Cases)
	s.MeanRecall /= float64(s.Cases)
}

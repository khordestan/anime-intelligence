package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/khordestan/anime-intelligence/internal/modules/intelligence"
)

func run(input io.Reader, output io.Writer, k int, coverageOnly bool) error {
	const maxInput = 8 << 20
	payload, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	if err != nil {
		return err
	}
	if len(payload) > maxInput {
		return errors.New("evaluation input exceeds 8 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var suite intelligence.EssentialsEvaluation
	if decoder.Decode(&suite) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("expected one evaluation fixture JSON object")
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if coverageOnly {
		if suite.Version != 1 || len(suite.Candidates) == 0 || len(suite.Relevant)+len(suite.Irrelevant)+len(suite.Cohorts) != 0 {
			return errors.New("coverage-only expects one nonempty unjudged v1 candidate pool")
		}
		ranking, err := intelligence.RankGlobalEssentials(suite.Candidates, k)
		if err != nil {
			return err
		}
		eligible := 0
		for _, candidate := range suite.Candidates {
			if len(candidate.Evidence) > 0 {
				eligible++
			}
		}
		return encoder.Encode(struct {
			Candidates int                            `json:"candidates"`
			Eligible   int                            `json:"eligibleCandidates"`
			Unjudged   int                            `json:"unjudgedCandidates"`
			Ranking    []intelligence.EssentialsMatch `json:"ranking"`
		}{len(suite.Candidates), eligible, len(suite.Candidates), ranking})
	}
	report, err := intelligence.EvaluateGlobalEssentials(suite, k)
	if err != nil {
		return err
	}
	return encoder.Encode(report)
}

func main() {
	k := flag.Int("k", 10, "number of ranked positions to evaluate")
	coverageOnly := flag.Bool("coverage-only", false, "rank one unjudged candidate pool without computing relevance metrics")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "pass the evaluation JSON on standard input")
		os.Exit(2)
	}
	if err := run(os.Stdin, os.Stdout, *k, *coverageOnly); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

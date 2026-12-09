package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/khordestan/anime-intelligence/internal/modules/intelligence"
)

type evaluationMode int

const (
	evaluate evaluationMode = iota
	coverageOnly
	reviewPacket
)

type reviewCandidate struct {
	AnimeID string `json:"animeId"`
	Title   string `json:"title"`
}

func run(input io.Reader, output io.Writer, k int, mode evaluationMode) error {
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
	if mode == coverageOnly || mode == reviewPacket {
		if suite.Version != 1 || len(suite.Candidates) == 0 || len(suite.Relevant)+len(suite.Irrelevant)+len(suite.Cohorts) != 0 {
			if mode == reviewPacket {
				return errors.New("review-packet expects one nonempty unjudged v1 candidate pool")
			}
			return errors.New("coverage-only expects one nonempty unjudged v1 candidate pool")
		}
		if mode == reviewPacket {
			// Share the evaluator's bounds and exact candidate validation, but
			// never select the packet from rankings or eligible candidates.
			if _, err := intelligence.RankGlobalEssentials(suite.Candidates, 1); err != nil {
				return err
			}
			return writeReviewPacket(encoder, suite.Candidates)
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

func writeReviewPacket(encoder *json.Encoder, candidates []intelligence.EssentialsCandidate) error {
	rows := make([]reviewCandidate, 0, len(candidates))
	digests := make(map[string][sha256.Size]byte, len(candidates))
	for _, candidate := range candidates {
		rows = append(rows, reviewCandidate{AnimeID: candidate.AnimeID, Title: candidate.Title})
		digests[candidate.AnimeID] = sha256.Sum256([]byte("global-essentials-review-v1:" + candidate.AnimeID))
	}
	slices.SortFunc(rows, func(a, b reviewCandidate) int {
		ha, hb := digests[a.AnimeID], digests[b.AnimeID]
		if order := bytes.Compare(ha[:], hb[:]); order != 0 {
			return order
		}
		return bytes.Compare([]byte(a.AnimeID), []byte(b.AnimeID))
	})
	return encoder.Encode(struct {
		Version    int               `json:"version"`
		Candidates []reviewCandidate `json:"candidates"`
	}{Version: 1, Candidates: rows})
}

func main() {
	k := flag.Int("k", 10, "number of ranked positions to evaluate")
	coverageFlag := flag.Bool("coverage-only", false, "rank one unjudged candidate pool without computing relevance metrics")
	packetFlag := flag.Bool("review-packet", false, "export every exact candidate ID and title without evidence or rank")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "pass the evaluation JSON on standard input")
		os.Exit(2)
	}
	mode := evaluate
	if *coverageFlag {
		mode = coverageOnly
	}
	if *packetFlag {
		if *coverageFlag {
			fmt.Fprintln(os.Stderr, "-coverage-only and -review-packet are mutually exclusive")
			os.Exit(2)
		}
		mode = reviewPacket
	}
	if err := run(os.Stdin, os.Stdout, *k, mode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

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

func run(input io.Reader, output io.Writer, k int) error {
	return runMode(input, output, k, false)
}

func decodeOne[T any](input io.Reader, target *T, name string) error {
	const maxInput = 8 << 20
	payload, err := io.ReadAll(io.LimitReader(input, maxInput+1))
	if err != nil {
		return err
	}
	if len(payload) > maxInput {
		return fmt.Errorf("%s input exceeds 8 MiB", name)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("expected one %s JSON object", name)
	}
	return nil
}

func runMode(input io.Reader, output io.Writer, k int, reviewPacket bool) error {
	return runWithJudgments(input, nil, output, k, reviewPacket)
}

func runWithJudgments(input, judgments io.Reader, output io.Writer, k int, reviewPacket bool) error {
	if reviewPacket && judgments != nil {
		return errors.New("-review-packet cannot be combined with -review-judgments")
	}
	var suite intelligence.DiscoveryEvaluationSuite
	if err := decodeOne(input, &suite, "evaluation fixture"); err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if reviewPacket {
		packet, err := intelligence.PrepareDiscoveryReview(suite)
		if err != nil {
			return err
		}
		return encoder.Encode(packet)
	}
	if judgments != nil {
		var labels intelligence.DiscoveryReviewJudgments
		if err := decodeOne(judgments, &labels, "review judgments"); err != nil {
			return err
		}
		report, err := intelligence.EvaluateDiscoveryReview(suite, labels, k)
		if err != nil {
			return err
		}
		return encoder.Encode(report)
	}
	report, err := intelligence.EvaluateDiscovery(suite, k)
	if err != nil {
		return err
	}
	return encoder.Encode(report)
}

func main() {
	k := flag.Int("k", 10, "number of ranked positions to evaluate")
	reviewPacket := flag.Bool("review-packet", false, "export every non-excluded exact catalog ID and title, without ranks")
	judgmentsPath := flag.String("review-judgments", "", "score unchanged public review identities with a separate packet-bound judgments JSON file")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "pass the evaluation JSON on standard input")
		os.Exit(2)
	}
	if *reviewPacket && *judgmentsPath != "" {
		fmt.Fprintln(os.Stderr, "-review-packet cannot be combined with -review-judgments")
		os.Exit(2)
	}
	var judgments io.Reader
	if *judgmentsPath != "" {
		file, err := os.Open(*judgmentsPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "could not open review judgments file")
			os.Exit(1)
		}
		defer file.Close()
		judgments = file
	}
	if err := runWithJudgments(os.Stdin, judgments, os.Stdout, *k, *reviewPacket); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

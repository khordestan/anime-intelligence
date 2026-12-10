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

func runMode(input io.Reader, output io.Writer, k int, reviewPacket bool) error {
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
	var suite intelligence.DiscoveryEvaluationSuite
	if decoder.Decode(&suite) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("expected one evaluation fixture JSON object")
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
	report, err := intelligence.EvaluateDiscovery(suite, k)
	if err != nil {
		return err
	}
	return encoder.Encode(report)
}

func main() {
	k := flag.Int("k", 10, "number of ranked positions to evaluate")
	reviewPacket := flag.Bool("review-packet", false, "export every non-excluded exact catalog ID and title, without ranks")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "pass the evaluation JSON on standard input")
		os.Exit(2)
	}
	if err := runMode(os.Stdin, os.Stdout, *k, *reviewPacket); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

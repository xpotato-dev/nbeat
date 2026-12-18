package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/xpotato-dev/nbeat"
)

func main() {
	args := flag.NewFlagSet("nbeat", flag.ContinueOnError)
	args.SetOutput(io.Discard) // never echo paths or invalid arguments
	ref := args.String("scope-ref", "", "")
	ttl := args.Int64("ttl", 30, "")
	if args.Parse(os.Args[1:]) != nil || args.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: nbeat --scope-ref REF [--ttl SECONDS] PATH")
		os.Exit(2)
	}
	r, err := nbeat.Sample(args.Arg(0), *ref, *ttl)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid observation parameters")
		os.Exit(2)
	}
	if json.NewEncoder(os.Stdout).Encode(r) != nil {
		os.Exit(1)
	}
}

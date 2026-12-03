// Command apiledger verifies the release migration ledger against published Go APIs.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/Tangerg/oolong/tooling/internal/apiledger"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg := apiledger.Config{Log: os.Stdout}
	flag.StringVar(&cfg.Root, "root", ".", "repository root")
	flag.StringVar(&cfg.ReleaseTag, "release", "", "check only the public module and changelog section belonging to this tag")
	flag.StringVar(&cfg.APIDiff, "apidiff", "apidiff", "apidiff executable")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := apiledger.Check(ctx, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

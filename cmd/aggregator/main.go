package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/kosachevds/repo-aggregator/internal/aggregator"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("not enough arguments")
		return
	}
	urls := os.Args[1:]

	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	result, err := aggregator.GetRepoInfo(sigCtx, urls...)
	if err != nil {
		fmt.Printf("failed: %v\n", err)
	}
	fmt.Printf("result: %v\n", result)
}

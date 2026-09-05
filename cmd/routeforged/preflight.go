package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"routeforge/internal/preflight"
)

func runPreflight(args []string, output io.Writer) error {
	return executePreflight(args, output, preflight.SystemChecker().Check)
}

func executePreflight(args []string, output io.Writer, check func(context.Context) preflight.Report) error {
	flags := flag.NewFlagSet("preflight", flag.ContinueOnError)
	flags.SetOutput(output)
	jsonOutput := flags.Bool("json", false, "emit a structured read-only deployment report")
	timeout := flags.Duration("timeout", 30*time.Second, "maximum total inspection time")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *timeout <= 0 {
		return fmt.Errorf("usage: routeforged preflight [-json] [-timeout 30s]; timeout must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	report := check(ctx)
	if *jsonOutput {
		if err := json.NewEncoder(output).Encode(report); err != nil {
			return err
		}
	} else {
		for _, check := range report.Checks {
			if _, err := fmt.Fprintf(output, "[%s] %s: %s\n", check.Level, check.ID, check.Message); err != nil {
				return err
			}
		}
	}
	if report.Blocked {
		return fmt.Errorf("deployment preflight blocked; review the report (no system changes made)")
	}
	return nil
}

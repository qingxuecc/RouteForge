package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"routeforge/internal/preflight"
)

func TestPreflightCLI(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		var output bytes.Buffer
		err := executePreflight([]string{"-json"}, &output, func(ctx context.Context) preflight.Report {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("missing timeout")
			}
			return preflight.Report{Blocked: blocked, Checks: []preflight.Check{{ID: "scope", Level: preflight.Warning, Message: "manual review required"}}}
		})
		if (err != nil) != blocked {
			t.Fatal("wrong exit result", err)
		}
		var report preflight.Report
		if err := json.Unmarshal(output.Bytes(), &report); err != nil || report.Blocked != blocked {
			t.Fatal("invalid report", output.String(), err)
		}
	}
	for _, args := range [][]string{{"-timeout=0"}, {"-timeout=-1s"}, {"unexpected"}, {"-unknown"}} {
		err := executePreflight(args, &bytes.Buffer{}, func(context.Context) preflight.Report {
			t.Fatal("invalid arguments invoked probes")
			return preflight.Report{}
		})
		if err == nil {
			t.Fatal("invalid arguments accepted")
		}
	}
}

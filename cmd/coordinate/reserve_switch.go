package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"coordinate/internal/coordinator"
	"coordinate/internal/savedpi"
)

func runReserveSwitch(ctx context.Context, c *coordinator.Coordinator, args []string, in io.Reader, out io.Writer, fail func(error) int, invalid func(string) int) int {
	if len(args) != 2 || args[1] != "--json" {
		return invalid("usage: coordinate _reserve-switch --json")
	}
	var request struct {
		Target      *coordinator.SessionTarget `json:"target"`
		SessionFile string                     `json:"session_file"`
	}
	decoder := json.NewDecoder(io.LimitReader(in, 65537))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.Target == nil || !filepath.IsAbs(request.SessionFile) {
		return invalid("invalid reserve-switch request")
	}
	snapshot, err := savedpi.Validate(request.SessionFile)
	if err != nil {
		return fail(refusal(fmt.Errorf("saved session refused: %w", err)))
	}
	reservation, err := c.ReserveSessionSwitch(ctx, *request.Target, snapshot, os.Getppid())
	if err != nil {
		return fail(refusal(err))
	}
	if err := json.NewEncoder(out).Encode(struct {
		OperationID string           `json:"operation_id"`
		Target      savedpi.Snapshot `json:"target"`
	}{OperationID: reservation.OperationID, Target: reservation.Target}); err != nil {
		return 1
	}
	return 0
}

func refusal(err error) error {
	return &coordinator.ActionError{ExitCode: 1, Diagnostic: coordinator.Diagnostic{Code: "resume_refused", Message: err.Error()}}
}

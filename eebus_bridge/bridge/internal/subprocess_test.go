// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

package internal

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRunGracefulShutdownOnCancel pins the add-on stop contract: cancelling
// the run context must SIGTERM the daemon so its clean shutdown runs (mDNS
// teardown, SHIP session close), not the exec.CommandContext default SIGKILL
// that wedges the gateway's SHIP session (#57 class). The child traps TERM
// and writes a marker file on the way out, so a SIGKILLed child would leave
// no marker behind and the test would fail.
func TestRunGracefulShutdownOnCancel(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	graceful := filepath.Join(dir, "graceful")

	script := "#!/bin/sh\n" +
		"echo started > " + started + "\n" +
		"trap 'echo graceful > " + graceful + "; exit 0' TERM\n" +
		"while :; do sleep 0.1; done\n"
	bin := filepath.Join(dir, "trapterm.sh")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sp := NewSubprocess(bin, nil, fakeLogger{})
	done := make(chan error, 1)
	go func() { done <- sp.Run(ctx, 0, func(io.Reader) {}) }()

	// Wait for the child to actually start (bounded poll, no fixed sleep).
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child did not start within 10s")
		}
		time.Sleep(20 * time.Millisecond)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned an error on shutdown: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatalf("Run did not return within 15s of cancel")
	}

	if _, err := os.Stat(graceful); err != nil {
		t.Fatalf("child was not terminated gracefully: no graceful marker (%v) — SIGTERM was not delivered", err)
	}
}

// TestRunReturnsOnPermanentCrash checks the bounded-restart contract: a child
// that fails to start more than maxRestarts+1 times makes Run return an
// error instead of looping forever.
func TestRunReturnsOnPermanentCrash(t *testing.T) {
	// /bin/false exits 1 immediately: start succeeds, Wait reports failure.
	sp := NewSubprocess("/bin/false", nil, fakeLogger{})

	ctx := context.Background()
	err := sp.Run(ctx, 1, func(io.Reader) {})
	if err == nil {
		t.Fatalf("expected an error after repeated crashes, got nil")
	}
}

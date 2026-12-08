package ssmrun

import (
	"bytes"
	"testing"
	"time"
)

func TestLogfQuiet(t *testing.T) {
	var buf bytes.Buffer
	Logf(&buf, false)("a %d", 1)
	Logf(&buf, true)("b %d", 2)
	if buf.String() != "a 1\n" {
		t.Fatalf("got %q", buf.String())
	}
}

func TestReportFailure(t *testing.T) {
	res := Result{Stderr: "err", Stdout: "out"}
	var quiet, verbose bytes.Buffer
	ReportFailure(&quiet, false, res)
	ReportFailure(&verbose, true, res)
	if quiet.String() != "err\n" {
		t.Fatalf("quiet got %q", quiet.String())
	}
	if verbose.String() != "err\nout\n" {
		t.Fatalf("verbose got %q", verbose.String())
	}
}

func TestTimestampUTC(t *testing.T) {
	loc := time.FixedZone("X", -6*3600)
	got := Timestamp(func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, loc) })
	if got != "2026-01-02-090405" {
		t.Fatalf("got %q", got)
	}
}

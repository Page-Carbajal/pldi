package ssmrun

import (
	"fmt"
	"io"
	"time"
)

// Logf returns a progress logger that writes one line per call to progress,
// or nothing when quiet is set.
func Logf(progress io.Writer, quiet bool) func(string, ...any) {
	return func(format string, args ...any) {
		if quiet {
			return
		}
		fmt.Fprintf(progress, format+"\n", args...)
	}
}

// ReportFailure echoes remote stderr (and stdout when verbose) after a failed command.
func ReportFailure(progress io.Writer, verbose bool, res Result) {
	if res.Stderr != "" {
		fmt.Fprintln(progress, res.Stderr)
	}
	if verbose && res.Stdout != "" {
		fmt.Fprintln(progress, res.Stdout)
	}
}

// Timestamp formats now() in UTC as YYYY-MM-DD-HHMMSS.
func Timestamp(now func() time.Time) string {
	return now().UTC().Format("2006-01-02-150405")
}

package canonical

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/punchlistdigital/pldi/internal/awsx"
	"github.com/punchlistdigital/pldi/internal/instances"
	"github.com/punchlistdigital/pldi/internal/ssmrun"
)

// RunOptions configures a canonical-domain run.
type RunOptions struct {
	IDOrName string
	Domain   string // main domain; www.x.com or x.com
	DocRoot  string // empty => DefaultDocRoot
	WPRoot   string
	Timeout  time.Duration
	DryRun   bool
	Verbose  bool
	Quiet    bool
	Progress io.Writer
	Stdout   io.Writer
	Now      func() time.Time
}

// Report is what the remote script printed through its pldi: markers.
type Report struct {
	URLs          []string // "wp-config WP_HOME dynamic", "db home https://x.com"
	Warnings      []string
	AllowOverride []string // "<file> ok|fixed|missing"
	Htaccess      string   // "changed backup=<path>|none", "unchanged", "restored"
	Restart       string   // "apache pid=<n>" or "skipped"
	Verify        []string // "<host> <code> <location>"
}

// ParseReport collects the pldi: markers from remote stdout.
func ParseReport(stdout string) Report {
	var r Report
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		switch key {
		case "pldi:url":
			r.URLs = append(r.URLs, val)
		case "pldi:warn":
			r.Warnings = append(r.Warnings, val)
		case "pldi:allowoverride":
			r.AllowOverride = append(r.AllowOverride, val)
		case "pldi:htaccess":
			r.Htaccess = val
		case "pldi:restart":
			r.Restart = val
		case "pldi:verify":
			r.Verify = append(r.Verify, val)
		}
	}
	return r
}

// Run resolves the instance, sends the canonical-domain script over SSM and
// prints a summary of what changed on the instance.
func Run(ctx context.Context, ec2 awsx.EC2API, ssmAPI awsx.SSMAPI, opts RunOptions) error {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Progress == nil {
		opts.Progress = io.Discard
	}

	c, err := Parse(opts.Domain)
	if err != nil {
		return err
	}
	logf := ssmrun.Logf(opts.Progress, opts.Quiet)

	logf("pldi: resolving %s", opts.IDOrName)
	inst, err := instances.Resolve(ctx, ec2, opts.IDOrName)
	if err != nil {
		return err
	}

	script, err := RenderScript(ScriptParams{
		Canonical: c,
		DocRoot:   opts.DocRoot,
		WPRoot:    opts.WPRoot,
		Timestamp: ssmrun.Timestamp(opts.Now),
	})
	if err != nil {
		return err
	}
	logf("pldi: instance %s (%s); main=%s; redirect=%s", inst.Name, inst.InstanceID, c.Main, c.Other)

	if opts.DryRun {
		fmt.Fprintln(opts.Stdout, "dry-run: .htaccess block")
		fmt.Fprint(opts.Stdout, RenderBlock(c))
		fmt.Fprintln(opts.Stdout, "dry-run: remote script")
		fmt.Fprintln(opts.Stdout, script)
		return nil
	}

	logf("pldi: sending SSM command")
	start := opts.Now()
	res, err := ssmrun.SendAndWait(ctx, ssmAPI, inst.InstanceID, script, ssmrun.Options{
		Timeout:   opts.Timeout,
		PollEvery: 2 * time.Second,
		Progress:  opts.Progress,
		Verbose:   opts.Verbose,
		Quiet:     opts.Quiet,
	})
	if err != nil {
		ssmrun.ReportFailure(opts.Progress, opts.Verbose, res)
		return err
	}

	elapsed := opts.Now().Sub(start)
	if elapsed < res.Duration {
		elapsed = res.Duration
	}
	writeSummary(opts.Stdout, inst.Name, inst.InstanceID, c, ParseReport(res.Stdout), elapsed)
	return nil
}

func writeSummary(w io.Writer, name, id string, c Canonical, r Report, elapsed time.Duration) {
	fmt.Fprintf(w, "instance: %s (%s)\n", name, id)
	fmt.Fprintf(w, "main: https://%s\n", c.Main)
	fmt.Fprintf(w, "redirect: %s -> %s\n", c.Other, c.Main)
	for _, u := range r.URLs {
		fmt.Fprintf(w, "url: %s\n", u)
	}
	for _, a := range r.AllowOverride {
		fmt.Fprintf(w, "allowoverride: %s\n", a)
	}
	if r.Htaccess != "" {
		fmt.Fprintf(w, "htaccess: %s\n", r.Htaccess)
	}
	if r.Restart != "" {
		fmt.Fprintf(w, "restart: %s\n", r.Restart)
	}
	for _, v := range r.Verify {
		fmt.Fprintf(w, "verify: %s\n", v)
	}
	for _, warn := range r.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warn)
	}
	fmt.Fprintf(w, "duration: %s\n", elapsed.Round(time.Second))
}

// Package canonical makes one host the main domain of a Bitnami WordPress
// site and 301-redirects the other form (www or bare) to it.
package canonical

import (
	"fmt"
	"regexp"
	"strings"
)

// Block markers delimit the managed section at the top of .htaccess.
const (
	BlockBegin = "# BEGIN pldi canonical-domain"
	BlockEnd   = "# END pldi canonical-domain"
)

// Canonical is the main host and the host redirected to it.
type Canonical struct {
	Main  string // host every request should end up on
	Other string // host that is 301-redirected to Main
	WWW   bool   // Main is the www form
}

var labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Parse validates a bare host name and derives the redirect pair from it.
// "www.example.com" makes www the main domain; "example.com" makes the bare
// domain the main one. Schemes, paths, ports and wildcards are rejected.
func Parse(input string) (Canonical, error) {
	host := strings.ToLower(strings.TrimSpace(input))
	host = strings.TrimSuffix(host, "/")
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return Canonical{}, fmt.Errorf("domain is required")
	}
	if strings.Contains(host, "://") {
		return Canonical{}, fmt.Errorf("domain %q: pass a bare host like example.com, not a URL", input)
	}
	if strings.ContainsAny(host, "/:*?#@ \t") {
		return Canonical{}, fmt.Errorf("domain %q: only a host name is allowed (no path, port or wildcard)", input)
	}
	if len(host) > 253 {
		return Canonical{}, fmt.Errorf("domain %q is too long", input)
	}
	labels := strings.Split(host, ".")
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return Canonical{}, fmt.Errorf("domain %q: invalid label %q", input, l)
		}
	}
	www := labels[0] == "www"
	base := labels
	if www {
		base = labels[1:]
	}
	if len(base) < 2 {
		return Canonical{}, fmt.Errorf("domain %q: need a full domain like example.com", input)
	}
	bare := strings.Join(base, ".")
	if www {
		return Canonical{Main: host, Other: bare, WWW: true}, nil
	}
	return Canonical{Main: bare, Other: "www." + bare}, nil
}

// RenderBlock returns the managed .htaccess section that redirects c.Other
// to https://c.Main, matching only the exact Other host (with optional port).
func RenderBlock(c Canonical) string {
	var b strings.Builder
	fmt.Fprintln(&b, BlockBegin)
	fmt.Fprintf(&b, "# Managed by pldi ec2:canonical-domain. Main domain: %s\n", c.Main)
	fmt.Fprintln(&b, "<IfModule mod_rewrite.c>")
	fmt.Fprintln(&b, "RewriteEngine On")
	fmt.Fprintf(&b, "RewriteCond %%{HTTP_HOST} ^%s(:[0-9]+)?$ [NC]\n", regexp.QuoteMeta(c.Other))
	fmt.Fprintf(&b, "RewriteRule ^(.*)$ https://%s/$1 [L,R=301]\n", c.Main)
	fmt.Fprintln(&b, "</IfModule>")
	fmt.Fprintln(&b, BlockEnd)
	return b.String()
}

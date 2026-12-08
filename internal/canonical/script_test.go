package canonical

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string) Canonical {
	t.Helper()
	c, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func renderFor(t *testing.T, domain string) string {
	t.Helper()
	s, err := RenderScript(ScriptParams{
		Canonical: mustParse(t, domain),
		WPRoot:    "/bitnami/wordpress",
		Timestamp: "2026-01-01-000000",
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRenderScriptBasics(t *testing.T) {
	s := renderFor(t, "example.com")
	for _, want := range []string{
		"set -euo pipefail",
		`MAIN="example.com"`,
		`OTHER="www.example.com"`,
		`DOCROOT="/opt/bitnami/wordpress"`,
		`WP_ROOT="/bitnami/wordpress"`,
		`VHOST_DIR="/opt/bitnami/apache/conf/vhosts"`,
		"pldi_read_db_const() {",
		"pldi:step preflight",
		"pldi:step check-urls",
		"pldi:step allowoverride",
		"pldi:step htaccess",
		"pldi:step restart",
		"pldi:step verify",
		"pldi:step done",
		"<<'PLDI_AWK'",
		"--defaults-extra-file",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("script missing %q", want)
		}
	}
	// The block travels as base64 so $1 and %{HTTP_HOST} never meet the shell.
	if strings.Contains(s, "RewriteRule ^(.*)$") {
		t.Fatal("rewrite block should not appear in plain text")
	}
}

func TestRenderScriptBlockRoundTrip(t *testing.T) {
	c := mustParse(t, "www.example.com")
	s := renderFor(t, "www.example.com")
	m := regexp.MustCompile(`BLOCK_B64="([A-Za-z0-9+/=]+)"`).FindStringSubmatch(s)
	if m == nil {
		t.Fatal("BLOCK_B64 not found")
	}
	got, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != RenderBlock(c) {
		t.Fatalf("decoded block mismatch:\n%s", got)
	}
}

func TestRenderScriptRejectsUnsafePaths(t *testing.T) {
	c := mustParse(t, "example.com")
	for _, p := range []ScriptParams{
		{Canonical: c, WPRoot: "/bitnami/wordpress", Timestamp: "t", DocRoot: "/opt/$(id)"},
		{Canonical: c, WPRoot: "relative", Timestamp: "t"},
		{Canonical: c, WPRoot: "/w", Timestamp: ""},
		{WPRoot: "/w", Timestamp: "t"},
	} {
		if _, err := RenderScript(p); err == nil {
			t.Fatalf("want error for %+v", p)
		}
	}
}

func writeScript(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "canonical.sh")
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScriptBashN(t *testing.T) {
	for _, d := range []string{"example.com", "www.example.com"} {
		out, err := exec.Command("bash", "-n", writeScript(t, renderFor(t, d))).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: bash -n: %v\n%s", d, err, out)
		}
	}
}

func TestScriptShellcheck(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck not installed")
	}
	for _, d := range []string{"example.com", "www.example.com"} {
		out, err := exec.Command("shellcheck", "-x", writeScript(t, renderFor(t, d))).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: shellcheck: %v\n%s", d, err, out)
		}
	}
}

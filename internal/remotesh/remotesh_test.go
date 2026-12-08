package remotesh

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

func TestParseDefinesPartials(t *testing.T) {
	fsys := fstest.MapFS{"x.sh.tmpl": {Data: []byte(`WP_ROOT={{.}}
{{template "wpconfig_reader" .}}
{{template "db_defaults" .}}
`)}}
	tmpl, err := Parse(fsys, "x.sh.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "x.sh.tmpl", "/bitnami/wordpress"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"WP_ROOT=/bitnami/wordpress",
		`WP_CONFIG="${WP_ROOT}/wp-config.php"`,
		"pldi_read_db_const() {",
		`echo "pldi:step parse-config"`,
		`DEFAULTS_FILE="${WORKDIR}/my.cnf"`,
		"unset DB_PASSWORD",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestParseMissingFile(t *testing.T) {
	if _, err := Parse(fstest.MapFS{}, "nope.tmpl"); err == nil {
		t.Fatal("expected error for missing template")
	}
}

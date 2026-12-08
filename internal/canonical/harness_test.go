package canonical

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSite is a temp Bitnami layout plus fake mariadb/curl/apachectl/ctlscript.
type fakeSite struct {
	t                         *testing.T
	root, docroot, wp, vhosts string
	bin, log, pidfile         string
	c                         Canonical
	restartDelay              string // seconds before fake gonit swaps the pid
	restartWait               int    // RestartWait passed to the script
}

// oldPID is the pid file content before a restart. It is never checked for
// liveness, so any value that is not the script's own pid works.
const oldPID = "999999"

const fakeVhost = `<VirtualHost 127.0.0.1:80 _default_:80>
  DocumentRoot %[1]s
  <Directory "%[1]s">
    Options -Indexes +FollowSymLinks -MultiViews
    AllowOverride %[2]s
    Require all granted
  </Directory>
  <Directory "%[1]s/wp-content/uploads">
    AllowOverride None
  </Directory>
</VirtualHost>
`

const dynamicURLs = `// define('WP_HOME', 'https://elsewhere.example');
define( 'WP_HOME', 'https://' . $_SERVER['HTTP_HOST'] . '/' );
define( 'WP_SITEURL', 'https://' . $_SERVER['HTTP_HOST'] . '/' );
`

func newFakeSite(t *testing.T, domain, allowOverride, urlDefines string) *fakeSite {
	t.Helper()
	if _, err := exec.LookPath("php"); err != nil {
		t.Skip("php not installed")
	}
	root := t.TempDir()
	s := &fakeSite{
		t: t, root: root,
		docroot: filepath.Join(root, "docroot"),
		wp:      filepath.Join(root, "wp"),
		vhosts:  filepath.Join(root, "vhosts"),
		bin:     filepath.Join(root, "bin"),
		log:     filepath.Join(root, "calls.log"),
		pidfile: filepath.Join(root, "httpd.pid"),
		c:       mustParse(t, domain),

		restartDelay: "0.3",
		restartWait:  10,
	}
	for _, d := range []string{s.docroot, s.wp, s.vhosts, s.bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.write(filepath.Join(s.wp, "wp-config.php"), `<?php
define( 'DB_NAME', 'wpdb' );
define( 'DB_USER', 'wpuser' );
define( 'DB_PASSWORD', 'secret' );
define( 'DB_HOST', 'localhost:3306' );
$table_prefix = 'wp_';
`+urlDefines, 0o644)
	for _, name := range []string{"wordpress-vhost.conf", "wordpress-https-vhost.conf"} {
		s.write(filepath.Join(s.vhosts, name), fmt.Sprintf(fakeVhost, s.docroot, allowOverride), 0o644)
	}
	s.write(filepath.Join(s.bin, "mariadb"), "#!/usr/bin/env bash\nprintf '%b' \"$FAKE_DB_ROWS\"\n", 0o755)
	s.write(s.pidfile, oldPID+"\n", 0o644)
	// Fake curl answers like the old Apache (no redirect) between a restart
	// request and the pid swap, as the real one did on a Bitnami instance.
	s.write(filepath.Join(s.bin, "curl"), `#!/usr/bin/env bash
host=""
while (($#)); do
  if [[ "$1" == --resolve ]]; then host="${2%%:*}"; shift; fi
  shift
done
if [[ -e "$FAKE_PIDFILE.pending" ]]; then printf '200 '; exit 0; fi
if [[ "$host" == "$FAKE_OTHER" ]]; then printf '%s' "$FAKE_OTHER_OUT"; else printf '%s' "$FAKE_MAIN_OUT"; fi
`, 0o755)
	s.write(filepath.Join(s.bin, "apachectl"), "#!/usr/bin/env bash\necho \"apachectl $*\" >> \"$FAKE_LOG\"\n", 0o755)
	// Fake ctlscript returns at once, like gonit, and the "new Apache" takes
	// over later: the pid file gets a live pid (the calling script's) after
	// FAKE_RESTART_DELAY seconds. A negative delay never restarts.
	s.write(filepath.Join(s.bin, "ctlscript.sh"), `#!/usr/bin/env bash
echo "ctlscript $*" >> "$FAKE_LOG"
: > "$FAKE_PIDFILE.pending"
if [[ "$FAKE_RESTART_DELAY" != -* ]]; then
  caller=$PPID
  ( sleep "$FAKE_RESTART_DELAY"; echo "$caller" > "$FAKE_PIDFILE"; rm -f "$FAKE_PIDFILE.pending" ) >/dev/null 2>&1 &
fi
`, 0o755)
	return s
}

func (s *fakeSite) write(path, body string, mode os.FileMode) {
	s.t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		s.t.Fatal(err)
	}
}

func (s *fakeSite) read(path string) string {
	s.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		s.t.Fatal(err)
	}
	return string(b)
}

// run renders and executes the script. dbHost is the host stored in the DB
// home/siteurl options; otherOut/mainOut are what fake curl prints.
func (s *fakeSite) run(dbHost, otherOut, mainOut string) (string, string, error) {
	s.t.Helper()
	script, err := RenderScript(ScriptParams{
		Canonical: s.c,
		DocRoot:   s.docroot,
		WPRoot:    s.wp,
		VhostDir:  s.vhosts,
		Apachectl: filepath.Join(s.bin, "apachectl"),
		CtlScript: filepath.Join(s.bin, "ctlscript.sh"),
		PidFile:   s.pidfile,
		Timestamp: "2026-01-01-000000",

		RestartWait: s.restartWait,
	})
	if err != nil {
		s.t.Fatal(err)
	}
	cmd := exec.Command("bash", writeScript(s.t, script))
	cmd.Env = append(os.Environ(),
		"PATH="+s.bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FAKE_LOG="+s.log,
		"FAKE_PIDFILE="+s.pidfile,
		"FAKE_RESTART_DELAY="+s.restartDelay,
		"FAKE_OTHER="+s.c.Other,
		"FAKE_OTHER_OUT="+otherOut,
		"FAKE_MAIN_OUT="+mainOut,
		fmt.Sprintf(`FAKE_DB_ROWS=home\thttps://%[1]s\nsiteurl\thttps://%[1]s\n`, dbHost),
	)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	return stdout.String(), stderr.String(), err
}

func (s *fakeSite) htaccess() string { return filepath.Join(s.docroot, ".htaccess") }

func TestScriptEndToEnd(t *testing.T) {
	s := newFakeSite(t, "example.com", "None", dynamicURLs)
	start := legacyBlock + "\n" + wpBlock
	s.write(s.htaccess(), start, 0o644)
	ok := "301 https://example.com/"

	stdout, stderr, err := s.run("www.example.com", ok, "200 ")
	if err != nil {
		t.Fatalf("%v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	for _, want := range []string{
		"pldi:url wp-config WP_HOME dynamic",
		"pldi:url wp-config WP_SITEURL dynamic",
		"pldi:warn db home is https://www.example.com, but wp-config WP_HOME overrides it",
		"/wordpress-vhost.conf fixed",
		"/wordpress-https-vhost.conf fixed",
		"pldi:htaccess changed backup=" + s.htaccess() + ".pldi-2026-01-01-000000.bak",
		"pldi:restart apache",
		"pldi:verify www.example.com 301 https://example.com/",
		"pldi:verify example.com 200 -",
		"pldi:step done",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout)
		}
	}
	if got, want := s.read(s.htaccess()), RenderBlock(s.c)+"\n"+wpBlock; got != want {
		t.Fatalf(".htaccess:\n%s", got)
	}
	if s.read(s.htaccess()+".pldi-2026-01-01-000000.bak") != start {
		t.Fatal("backup does not hold the original .htaccess")
	}
	vhost := s.read(filepath.Join(s.vhosts, "wordpress-vhost.conf"))
	if strings.Count(vhost, "AllowOverride All") != 1 || strings.Count(vhost, "AllowOverride None") != 1 {
		t.Fatalf("only the docroot Directory block should change:\n%s", vhost)
	}
	if log := s.read(s.log); !strings.Contains(log, "apachectl -t") || !strings.Contains(log, "ctlscript restart apache") {
		t.Fatalf("calls: %s", log)
	}

	// Re-run: nothing to change, no restart.
	_ = os.Remove(s.log)
	stdout, stderr, err = s.run("www.example.com", ok, "200 ")
	if err != nil {
		t.Fatalf("re-run: %v\n%s\n%s", err, stdout, stderr)
	}
	for _, want := range []string{"pldi:htaccess unchanged", "pldi:restart skipped", "/wordpress-vhost.conf ok"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("re-run stdout missing %q:\n%s", want, stdout)
		}
	}
	if _, err := os.Stat(s.log); err == nil {
		t.Fatal("re-run should not call apachectl or ctlscript")
	}
}

func TestScriptCreatesMissingHtaccess(t *testing.T) {
	s := newFakeSite(t, "www.example.com", "All", dynamicURLs)
	stdout, stderr, err := s.run("www.example.com", "301 https://www.example.com/", "200 ")
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "pldi:htaccess changed backup=none") {
		t.Fatalf("stdout:\n%s", stdout)
	}
	if s.read(s.htaccess()) != RenderBlock(s.c) {
		t.Fatalf(".htaccess:\n%s", s.read(s.htaccess()))
	}
}

func TestScriptURLMismatchChangesNothing(t *testing.T) {
	cases := []struct {
		name, defines, dbHost, wantErr string
	}{
		{"db_without_override", "", "www.example.com", "db option home is https://www.example.com"},
		{"literal_wp_home", "define('WP_HOME', 'https://www.example.com');\ndefine('WP_SITEURL', 'https://www.example.com');\n", "example.com", "WP_HOME in wp-config.php points at www.example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newFakeSite(t, "example.com", "None", tc.defines)
			s.write(s.htaccess(), wpBlock, 0o644)
			stdout, stderr, err := s.run(tc.dbHost, "301 https://example.com/", "200 ")
			if err == nil {
				t.Fatalf("want failure\n%s", stdout)
			}
			if !strings.Contains(stderr, tc.wantErr) || !strings.Contains(stderr, "nothing was changed") {
				t.Fatalf("stderr:\n%s", stderr)
			}
			if s.read(s.htaccess()) != wpBlock {
				t.Fatal(".htaccess changed")
			}
			if strings.Contains(s.read(filepath.Join(s.vhosts, "wordpress-vhost.conf")), "AllowOverride All") {
				t.Fatal("vhost changed")
			}
		})
	}
}

func TestScriptLiteralMatchingWPHomePasses(t *testing.T) {
	s := newFakeSite(t, "example.com", "All", "define('WP_HOME', 'https://example.com');\ndefine('WP_SITEURL', 'https://example.com/');\n")
	stdout, stderr, err := s.run("example.com", "301 https://example.com/", "200 ")
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "pldi:url wp-config WP_HOME example.com") {
		t.Fatalf("stdout:\n%s", stdout)
	}
}

func TestScriptVerifyFailureRestores(t *testing.T) {
	cases := []struct {
		name, otherOut, mainOut, wantErr string
	}{
		{"no_redirect", "200 ", "200 ", "want 301 https://example.com/"},
		{"loop", "301 https://example.com/", "301 https://www.example.com/", "redirect loop"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newFakeSite(t, "example.com", "All", dynamicURLs)
			s.write(s.htaccess(), wpBlock, 0o644)
			stdout, stderr, err := s.run("example.com", tc.otherOut, tc.mainOut)
			if err == nil {
				t.Fatalf("want failure\n%s", stdout)
			}
			if !strings.Contains(stderr, tc.wantErr) || !strings.Contains(stdout, "pldi:htaccess restored") {
				t.Fatalf("stdout:\n%s\nstderr:\n%s", stdout, stderr)
			}
			if s.read(s.htaccess()) != wpBlock {
				t.Fatalf(".htaccess not restored:\n%s", s.read(s.htaccess()))
			}
		})
	}
}

func TestScriptRestartTimeoutRestores(t *testing.T) {
	s := newFakeSite(t, "example.com", "None", dynamicURLs)
	s.restartDelay = "-1"
	s.restartWait = 1
	s.write(s.htaccess(), wpBlock, 0o644)
	stdout, stderr, err := s.run("example.com", "301 https://example.com/", "200 ")
	if err == nil {
		t.Fatalf("want failure\n%s", stdout)
	}
	if !strings.Contains(stderr, "apache did not restart within 1s") || !strings.Contains(stdout, "pldi:htaccess restored") {
		t.Fatalf("stdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	if strings.Contains(stdout, "pldi:step verify") {
		t.Fatal("verify should not run against the old Apache")
	}
	if s.read(s.htaccess()) != wpBlock {
		t.Fatalf(".htaccess not restored:\n%s", s.read(s.htaccess()))
	}
}

func TestScriptUnsupportedAllowOverride(t *testing.T) {
	s := newFakeSite(t, "example.com", "AuthConfig", dynamicURLs)
	_, stderr, err := s.run("example.com", "301 https://example.com/", "200 ")
	if err == nil || !strings.Contains(stderr, "need All or FileInfo") {
		t.Fatalf("err=%v stderr:\n%s", err, stderr)
	}
}

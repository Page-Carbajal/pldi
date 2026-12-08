package canonical

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"regexp"

	"github.com/punchlistdigital/pldi/internal/remotesh"
)

// Bitnami defaults for the paths the remote script touches.
const (
	DefaultDocRoot   = "/opt/bitnami/wordpress"
	DefaultVhostDir  = "/opt/bitnami/apache/conf/vhosts"
	DefaultApachectl = "/opt/bitnami/apache/bin/apachectl"
	DefaultCtlScript = "/opt/bitnami/ctlscript.sh"
	DefaultPidFile   = "/opt/bitnami/apache/var/run/httpd.pid"

	// DefaultRestartWait is how many seconds the script waits for a new
	// Apache master process after asking gonit to restart it.
	DefaultRestartWait = 60
)

//go:embed canonical.sh.tmpl merge.awk
var scriptFS embed.FS

var scriptTmpl = remotesh.MustParse(scriptFS, "canonical.sh.tmpl")

// MergeAWK is the awk program that strips managed and legacy redirect blocks
// from an .htaccess file.
var MergeAWK = mustRead("merge.awk")

// ScriptParams are values rendered into the remote bash template.
type ScriptParams struct {
	Canonical Canonical
	DocRoot   string // holds the .htaccess Apache reads
	WPRoot    string // holds wp-config.php
	Timestamp string // suffix for backup files
	VhostDir  string
	Apachectl string
	CtlScript string
	PidFile   string // Apache master pid file, watched across the restart
	HTTPPort  string
	HTTPSPort string

	RestartWait int // seconds to wait for the restart; 0 means DefaultRestartWait
}

type scriptData struct {
	Main, Other                     string
	DocRoot, WPRoot, VhostDir       string
	Apachectl, CtlScript, Timestamp string
	PidFile                         string
	HTTPPort, HTTPSPort             string
	RestartWait                     int
	BlockB64, MergeAWK              string
}

// RenderScript returns the bash script for SSM Run Command.
func RenderScript(p ScriptParams) (string, error) {
	if p.Canonical.Main == "" || p.Canonical.Other == "" {
		return "", fmt.Errorf("canonical main and other hosts are required")
	}
	if p.WPRoot == "" || p.Timestamp == "" {
		return "", fmt.Errorf("wp_root and timestamp are required")
	}
	d := scriptData{
		Main:      p.Canonical.Main,
		Other:     p.Canonical.Other,
		DocRoot:   orDefault(p.DocRoot, DefaultDocRoot),
		WPRoot:    p.WPRoot,
		VhostDir:  orDefault(p.VhostDir, DefaultVhostDir),
		Apachectl: orDefault(p.Apachectl, DefaultApachectl),
		CtlScript: orDefault(p.CtlScript, DefaultCtlScript),
		PidFile:   orDefault(p.PidFile, DefaultPidFile),
		Timestamp: p.Timestamp,
		HTTPPort:  orDefault(p.HTTPPort, "80"),
		HTTPSPort: orDefault(p.HTTPSPort, "443"),
		BlockB64:  base64.StdEncoding.EncodeToString([]byte(RenderBlock(p.Canonical))),
		MergeAWK:  MergeAWK,

		RestartWait: p.RestartWait,
	}
	if d.RestartWait <= 0 {
		d.RestartWait = DefaultRestartWait
	}
	if err := checkPaths(d); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := scriptTmpl.ExecuteTemplate(&buf, "canonical.sh.tmpl", d); err != nil {
		return "", fmt.Errorf("render canonical script: %w", err)
	}
	return buf.String(), nil
}

var safePathRe = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)

func checkPaths(d scriptData) error {
	for name, v := range map[string]string{
		"docroot": d.DocRoot, "wp_root": d.WPRoot, "vhost dir": d.VhostDir,
		"apachectl": d.Apachectl, "ctlscript": d.CtlScript, "pid file": d.PidFile,
	} {
		if !safePathRe.MatchString(v) {
			return fmt.Errorf("%s %q must be an absolute path of letters, digits, '.', '_', '-' and '/'", name, v)
		}
	}
	return nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func mustRead(name string) string {
	b, err := scriptFS.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

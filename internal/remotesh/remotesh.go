// Package remotesh holds bash template partials shared by the remote scripts
// that pldi sends over SSM.
//
// Partials:
//   - "wpconfig_reader": sets WP_CONFIG from WP_ROOT, fails when it is missing,
//     and defines pldi_read_db_const KEY.
//   - "db_defaults": reads DB_NAME/DB_USER/DB_PASSWORD/DB_HOST, splits host and
//     port, and writes a 0600 client defaults file at DEFAULTS_FILE under WORKDIR.
package remotesh

import (
	"embed"
	"fmt"
	"io/fs"
	"text/template"
)

//go:embed wpconfig.sh.tmpl
var partials embed.FS

// Parse returns a template named name, parsed from fsys, with the shared
// partials already defined. Execute it with ExecuteTemplate(w, name, data).
func Parse(fsys fs.FS, name string) (*template.Template, error) {
	t, err := template.New(name).ParseFS(partials, "wpconfig.sh.tmpl")
	if err != nil {
		return nil, fmt.Errorf("parse remotesh partials: %w", err)
	}
	t, err = t.ParseFS(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	return t, nil
}

// MustParse is Parse for package-level template variables; it panics on error.
func MustParse(fsys fs.FS, name string) *template.Template {
	return template.Must(Parse(fsys, name))
}

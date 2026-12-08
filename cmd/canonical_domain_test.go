package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestCanonicalDomainArgs(t *testing.T) {
	app := testApp(t)
	app.EC2 = snapTestEC2{}
	app.SSM = &snapTestSSM{}
	for _, args := range [][]string{
		{"ec2:canonical-domain"},
		{"ec2:canonical-domain", "i-abc"},
		{"ec2:canonical-domain", "i-abc", "example.com", "extra"},
	} {
		root := NewRootCmd(app)
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})
		root.SetArgs(args)
		if err := root.Execute(); err == nil {
			t.Fatalf("expected arg error for %v", args)
		}
	}
}

func TestCanonicalDomainInvalidDomain(t *testing.T) {
	app := testApp(t)
	ssmAPI := &snapTestSSM{}
	app.EC2 = snapTestEC2{}
	app.SSM = ssmAPI
	root := NewRootCmd(app)
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"ec2:canonical-domain", "i-abc", "example.com/blog"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "only a host name") {
		t.Fatalf("err=%v", err)
	}
	if ssmAPI.sent {
		t.Fatal("sent SSM for invalid domain")
	}
}

func TestCanonicalDomainDryRun(t *testing.T) {
	app := testApp(t)
	ssmAPI := &snapTestSSM{}
	app.EC2 = snapTestEC2{}
	app.SSM = ssmAPI
	root := NewRootCmd(app)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"ec2:canonical-domain", "demo", "www.example.com", "--dry-run", "--docroot", "/srv/wp", "--wp-root", "/srv/data"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if ssmAPI.sent {
		t.Fatal("dry-run sent SSM")
	}
	for _, want := range []string{"https://www.example.com/$1", `DOCROOT="/srv/wp"`, `WP_ROOT="/srv/data"`} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("missing %q:\n%s", want, buf.String())
		}
	}
}

func TestCanonicalDomainRunsSSM(t *testing.T) {
	app := testApp(t)
	ssmAPI := &snapTestSSM{}
	app.EC2 = snapTestEC2{}
	app.SSM = ssmAPI
	root := NewRootCmd(app)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"ec2:canonical-domain", "i-abc", "example.com", "-q"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !ssmAPI.sent || !strings.Contains(buf.String(), "redirect: www.example.com -> example.com") {
		t.Fatalf("sent=%v out=%s", ssmAPI.sent, buf.String())
	}
}

func TestCanonicalDomainVerboseQuietConflict(t *testing.T) {
	app := testApp(t)
	app.EC2 = snapTestEC2{}
	root := NewRootCmd(app)
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"ec2:canonical-domain", "i-abc", "example.com", "-v", "-q", "--dry-run"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "cannot use --verbose and --quiet") {
		t.Fatalf("err=%v", err)
	}
}

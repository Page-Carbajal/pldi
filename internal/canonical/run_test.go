package canonical

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

var fixedNow = func() time.Time { return time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC) }

type stubEC2 struct{}

func (stubEC2) DescribeInstances(context.Context, *ec2.DescribeInstancesInput, ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	return &ec2.DescribeInstancesOutput{Reservations: []ec2types.Reservation{{Instances: []ec2types.Instance{{
		InstanceId: aws.String("i-123"),
		State:      &ec2types.InstanceState{Name: ec2types.InstanceStateNameRunning},
		Tags:       []ec2types.Tag{{Key: aws.String("Name"), Value: aws.String("arvada")}},
	}}}}}, nil
}

type stubSSM struct {
	sent   bool
	script string
	status ssmtypes.CommandInvocationStatus
	stdout string
	stderr string
}

func (s *stubSSM) DescribeInstanceInformation(context.Context, *ssm.DescribeInstanceInformationInput, ...func(*ssm.Options)) (*ssm.DescribeInstanceInformationOutput, error) {
	return &ssm.DescribeInstanceInformationOutput{InstanceInformationList: []ssmtypes.InstanceInformation{{
		InstanceId: aws.String("i-123"), PingStatus: ssmtypes.PingStatusOnline,
	}}}, nil
}

func (s *stubSSM) SendCommand(_ context.Context, in *ssm.SendCommandInput, _ ...func(*ssm.Options)) (*ssm.SendCommandOutput, error) {
	s.sent = true
	s.script = in.Parameters["commands"][0]
	return &ssm.SendCommandOutput{Command: &ssmtypes.Command{CommandId: aws.String("c")}}, nil
}

func (s *stubSSM) GetCommandInvocation(context.Context, *ssm.GetCommandInvocationInput, ...func(*ssm.Options)) (*ssm.GetCommandInvocationOutput, error) {
	return &ssm.GetCommandInvocationOutput{
		Status:                s.status,
		StandardOutputContent: aws.String(s.stdout),
		StandardErrorContent:  aws.String(s.stderr),
	}, nil
}

const sampleStdout = `pldi:step preflight
pldi:step parse-config
pldi:step check-urls
pldi:url wp-config WP_HOME dynamic
pldi:url db home https://www.example.com
pldi:warn db home is https://www.example.com, but wp-config WP_HOME overrides it
pldi:step allowoverride
pldi:allowoverride /opt/bitnami/apache/conf/vhosts/wordpress-vhost.conf fixed
pldi:allowoverride /opt/bitnami/apache/conf/vhosts/wordpress-https-vhost.conf ok
pldi:step htaccess
pldi:htaccess changed backup=/opt/bitnami/wordpress/.htaccess.pldi-2026-01-02-150405.bak
pldi:step restart
pldi:restart apache
pldi:step verify
pldi:verify www.example.com 301 https://example.com/
pldi:verify example.com 200 -
pldi:step done
`

func TestParseReport(t *testing.T) {
	r := ParseReport(sampleStdout)
	if len(r.URLs) != 2 || len(r.Warnings) != 1 || len(r.AllowOverride) != 2 || len(r.Verify) != 2 {
		t.Fatalf("%+v", r)
	}
	if r.Htaccess != "changed backup=/opt/bitnami/wordpress/.htaccess.pldi-2026-01-02-150405.bak" || r.Restart != "apache" {
		t.Fatalf("%+v", r)
	}
}

func TestRunInvalidDomainFailsBeforeAWS(t *testing.T) {
	ssmAPI := &stubSSM{}
	err := Run(context.Background(), stubEC2{}, ssmAPI, RunOptions{IDOrName: "arvada", Domain: "https://example.com", WPRoot: "/bitnami/wordpress"})
	if err == nil || !strings.Contains(err.Error(), "not a URL") {
		t.Fatalf("err=%v", err)
	}
	if ssmAPI.sent {
		t.Fatal("sent SSM for invalid domain")
	}
}

func TestRunDryRun(t *testing.T) {
	ssmAPI := &stubSSM{}
	out, progress := &bytes.Buffer{}, &bytes.Buffer{}
	err := Run(context.Background(), stubEC2{}, ssmAPI, RunOptions{
		IDOrName: "arvada", Domain: "www.example.com", WPRoot: "/bitnami/wordpress",
		DryRun: true, Stdout: out, Progress: progress, Now: fixedNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ssmAPI.sent {
		t.Fatal("dry-run sent SSM")
	}
	for _, want := range []string{
		"dry-run: .htaccess block",
		`RewriteCond %{HTTP_HOST} ^example\.com(:[0-9]+)?$ [NC]`,
		"RewriteRule ^(.*)$ https://www.example.com/$1 [L,R=301]",
		"dry-run: remote script",
		`TS="2026-01-02-150405"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("dry-run missing %q:\n%s", want, out.String())
		}
	}
	if !strings.Contains(progress.String(), "main=www.example.com; redirect=example.com") {
		t.Fatalf("progress: %s", progress.String())
	}
}

func TestRunSummary(t *testing.T) {
	ssmAPI := &stubSSM{status: ssmtypes.CommandInvocationStatusSuccess, stdout: sampleStdout}
	out := &bytes.Buffer{}
	err := Run(context.Background(), stubEC2{}, ssmAPI, RunOptions{
		IDOrName: "arvada", Domain: "example.com", WPRoot: "/bitnami/wordpress",
		Stdout: out, Now: fixedNow, Quiet: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ssmAPI.script, `MAIN="example.com"`) {
		t.Fatal("script not sent")
	}
	for _, want := range []string{
		"instance: arvada (i-123)",
		"main: https://example.com",
		"redirect: www.example.com -> example.com",
		"url: wp-config WP_HOME dynamic",
		"allowoverride: /opt/bitnami/apache/conf/vhosts/wordpress-vhost.conf fixed",
		"htaccess: changed backup=",
		"restart: apache",
		"verify: www.example.com 301 https://example.com/",
		"warning: db home is https://www.example.com",
		"duration:",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("summary missing %q:\n%s", want, out.String())
		}
	}
}

func TestRunRemoteFailureEchoesStderr(t *testing.T) {
	ssmAPI := &stubSSM{status: ssmtypes.CommandInvocationStatusFailed, stderr: "WordPress URLs do not match example.com; nothing was changed"}
	progress := &bytes.Buffer{}
	err := Run(context.Background(), stubEC2{}, ssmAPI, RunOptions{
		IDOrName: "arvada", Domain: "example.com", WPRoot: "/bitnami/wordpress",
		Progress: progress, Now: fixedNow,
	})
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(progress.String(), "nothing was changed") {
		t.Fatalf("progress: %s", progress.String())
	}
}

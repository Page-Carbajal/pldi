package canonical

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in      string
		main    string
		other   string
		www     bool
		wantErr bool
	}{
		{in: "example.com", main: "example.com", other: "www.example.com"},
		{in: "www.example.com", main: "www.example.com", other: "example.com", www: true},
		{in: "  WWW.Example.COM ", main: "www.example.com", other: "example.com", www: true},
		{in: "example.com.", main: "example.com", other: "www.example.com"},
		{in: "example.com/", main: "example.com", other: "www.example.com"},
		{in: "arvada-roofing.co.uk", main: "arvada-roofing.co.uk", other: "www.arvada-roofing.co.uk"},
		{in: "", wantErr: true},
		{in: "https://example.com", wantErr: true},
		{in: "example.com/path", wantErr: true},
		{in: "example.com:8080", wantErr: true},
		{in: "*.example.com", wantErr: true},
		{in: "localhost", wantErr: true},
		{in: "www.com", wantErr: true},
		{in: "-bad.com", wantErr: true},
		{in: "exa_mple.com", wantErr: true},
		{in: "exämple.com", wantErr: true},
		{in: "a..com", wantErr: true},
		{in: "ex$ample.com", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := Parse(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Main != tc.main || got.Other != tc.other || got.WWW != tc.www {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestRenderBlockBare(t *testing.T) {
	c, err := Parse("arvadaroofingcompanies.com")
	if err != nil {
		t.Fatal(err)
	}
	want := `# BEGIN pldi canonical-domain
# Managed by pldi ec2:canonical-domain. Main domain: arvadaroofingcompanies.com
<IfModule mod_rewrite.c>
RewriteEngine On
RewriteCond %{HTTP_HOST} ^www\.arvadaroofingcompanies\.com(:[0-9]+)?$ [NC]
RewriteRule ^(.*)$ https://arvadaroofingcompanies.com/$1 [L,R=301]
</IfModule>
# END pldi canonical-domain
`
	if got := RenderBlock(c); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderBlockWWW(t *testing.T) {
	c, err := Parse("www.arvadaroofingcompanies.com")
	if err != nil {
		t.Fatal(err)
	}
	want := `# BEGIN pldi canonical-domain
# Managed by pldi ec2:canonical-domain. Main domain: www.arvadaroofingcompanies.com
<IfModule mod_rewrite.c>
RewriteEngine On
RewriteCond %{HTTP_HOST} ^arvadaroofingcompanies\.com(:[0-9]+)?$ [NC]
RewriteRule ^(.*)$ https://www.arvadaroofingcompanies.com/$1 [L,R=301]
</IfModule>
# END pldi canonical-domain
`
	if got := RenderBlock(c); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

package canonical

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const wpBlock = `# BEGIN WordPress
<IfModule mod_rewrite.c>
RewriteEngine On
RewriteBase /
RewriteRule ^index\.php$ - [L]
RewriteCond %{REQUEST_FILENAME} !-f
RewriteCond %{REQUEST_FILENAME} !-d
RewriteRule . /index.php [L]
</IfModule>
# END WordPress
`

const breezeBlock = `#Begin GzipofBreezeWPCache
<IfModule mod_deflate.c>
AddOutputFilterByType DEFLATE text/html
</IfModule>
#End GzipofBreezeWPCache
`

const legacyBlock = `# WWW Redirect 
<IfModule mod_rewrite.c>
RewriteEngine On
RewriteCond %{HTTP_HOST} ^www\.(.+)$ [NC]
RewriteRule ^(.*)$ https://%1/$1 [L,R=301]
</IfModule>
`

// runMerge runs merge.awk over input and returns stdout and the exit error.
func runMerge(t *testing.T, input string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	prog := filepath.Join(dir, "merge.awk")
	in := filepath.Join(dir, "htaccess")
	if err := os.WriteFile(prog, []byte(MergeAWK), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("awk", "-f", prog, in).Output()
	return string(out), err
}

// merged mimics the remote script: block, blank line, then the merged rest.
func merged(t *testing.T, c Canonical, current string) string {
	t.Helper()
	rest, err := runMerge(t, current)
	if err != nil {
		t.Fatal(err)
	}
	if rest == "" {
		return RenderBlock(c)
	}
	return RenderBlock(c) + "\n" + rest
}

func TestMergeStripsBlocks(t *testing.T) {
	pldiBare := RenderBlock(Canonical{Main: "x.com", Other: "www.x.com"})
	cases := []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"stock", wpBlock, wpBlock},
		{"leading_blank_lines", "\n\n" + wpBlock, wpBlock},
		{"legacy_above_breeze", legacyBlock + "\n" + breezeBlock + "\n" + wpBlock, breezeBlock + "\n" + wpBlock},
		{"legacy_crlf", "# WWW Redirect\r\n<IfModule mod_rewrite.c>\r\nRewriteEngine On\r\n</IfModule>\r\n" + wpBlock, wpBlock},
		{"pldi_block", pldiBare + "\n" + wpBlock, wpBlock},
		{"pldi_and_legacy", pldiBare + "\n" + legacyBlock + wpBlock, wpBlock},
		{"pldi_in_middle", breezeBlock + pldiBare + wpBlock, breezeBlock + wpBlock},
		{
			"legacy_lookalike_kept",
			"# WWW Redirect notes\nHeader set X-Foo bar\n" + wpBlock,
			"# WWW Redirect notes\nHeader set X-Foo bar\n" + wpBlock,
		},
		{
			"legacy_unterminated_kept",
			"# WWW Redirect\n<IfModule mod_rewrite.c>\nRewriteEngine On\n",
			"# WWW Redirect\n<IfModule mod_rewrite.c>\nRewriteEngine On\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := runMerge(t, tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

func TestMergeUnterminatedPLDIBlockFails(t *testing.T) {
	_, err := runMerge(t, BlockBegin+"\nRewriteEngine On\n"+wpBlock)
	if err == nil {
		t.Fatal("want error for unterminated pldi block")
	}
}

func TestMergeIdempotentAndSwitch(t *testing.T) {
	bare := Canonical{Main: "x.com", Other: "www.x.com"}
	www := Canonical{Main: "www.x.com", Other: "x.com", WWW: true}
	start := legacyBlock + "\n" + breezeBlock + "\n" + wpBlock

	first := merged(t, bare, start)
	if again := merged(t, bare, first); again != first {
		t.Fatalf("re-run changed file:\n%s\n---\n%s", first, again)
	}
	switched := merged(t, www, first)
	want := RenderBlock(www) + "\n" + breezeBlock + "\n" + wpBlock
	if switched != want {
		t.Fatalf("switch got:\n%s\nwant:\n%s", switched, want)
	}
	if merged(t, bare, "") != RenderBlock(bare) {
		t.Fatal("empty file should become just the block")
	}
}

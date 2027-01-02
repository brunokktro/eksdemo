package highlight

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var codes = regexp.MustCompile("\x1b\\[[0-9;]*m")

func strip(s string) string { return codes.ReplaceAllString(s, "") }

const sample = `# No NAT gateway from eksctl
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  version: "1.37"
  tags:
    eksdemo.io/version: 0.32.0

addons:
- name: vpc-cni
  version: latest
  configurationValues: |-
    enableNetworkPolicy: "true"
    env:
      ENABLE_PREFIX_DELEGATION: "false"
iam:
  withOIDC: true
  serviceAccounts:
  - metadata:
      name: karpenter
    attachPolicyARNs:
    - arn:aws:iam::aws:policy/service-role/AmazonEBSCSIDriverPolicy
    replicas: 3
    ratio: -0.5
    nothing: null
    url: https://example.com:8443/path
    "quoted key": yes
    empty:
`

func TestColorizeKeepsTheText(t *testing.T) {
	got := colorize(sample)
	if strip(got) != sample {
		t.Fatalf("the text changed:\n%q\nwant:\n%q", strip(got), sample)
	}
	if got == sample {
		t.Fatal("nothing was colored")
	}
}

func TestColorizeLines(t *testing.T) {
	cases := []struct{ in, want string }{
		{"name: blue", key + "name" + reset + ": blue"},
		{"  name: blue", "  " + key + "name" + reset + ": blue"},
		{"- name: vpc-cni", "- " + key + "name" + reset + ": vpc-cni"},
		{"  - - name: x", "  - - " + key + "name" + reset + ": x"},
		{"metadata:", key + "metadata" + reset + ":"},
		{"replicas: 3", key + "replicas" + reset + ": " + scalar + "3" + reset},
		{"ratio:   -0.5", key + "ratio" + reset + ":   " + scalar + "-0.5" + reset},
		{"withOIDC: true", key + "withOIDC" + reset + ": " + scalar + "true" + reset},
		{"nothing: null  ", key + "nothing" + reset + ": " + scalar + "null" + reset + "  "},
		{`version: "1.37"`, key + "version" + reset + `: "1.37"`},
		{"eksdemo.io/version: 0.32.0", key + "eksdemo.io/version" + reset + ": 0.32.0"},
		{"url: https://example.com:8443/path", key + "url" + reset + ": https://example.com:8443/path"},
		{`"quoted key": yes`, key + `"quoted key"` + reset + ": yes"},
		{`'a: b': c`, key + `'a: b'` + reset + ": c"},
		{"# a comment: with a colon", faint + "# a comment: with a colon" + reset},
		{"  # indented", "  " + faint + "# indented" + reset},
		{"---", faint + "---" + reset},

		// Not keys.
		{"- arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy", "- arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy"},
		{"- 10:30", "- 10:30"},
		{`- "text: with a colon"`, `- "text: with a colon"`},
		{`"text: with a colon"`, `"text: with a colon"`},
		{"{a: 1, b: 2}", "{a: 1, b: 2}"},
		{"[a, b]", "[a, b]"},
		{"- plain item", "- plain item"},
		{"", ""},
		{"   ", "   "},
		{"kubectl create -f https://example.com/x.yaml", "kubectl create -f https://example.com/x.yaml"},
	}

	for _, c := range cases {
		if got := colorize(c.in); got != c.want {
			t.Errorf("colorize(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestColorizeLeavesABlockThatIsAListItemAlone(t *testing.T) {
	in := "items:\n- |\n  Version: 2012\n- name: x"
	want := key + "items" + reset + ":\n- |\n  Version: 2012\n- " + key + "name" + reset + ": x"

	if got := colorize(in); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}

func TestColorizeLeavesBlocksOfTextAlone(t *testing.T) {
	in := "policy: |\n  Version: 2012\n\n  Statement: true\nnext: 1\n  - key: >-\n      folded: text\n    after: 2"
	want := key + "policy" + reset + ": |\n  Version: 2012\n\n  Statement: true\n" +
		key + "next" + reset + ": " + scalar + "1" + reset + "\n" +
		"  - " + key + "key" + reset + ": >-\n      folded: text\n" +
		"    " + key + "after" + reset + ": " + scalar + "2" + reset

	if got := colorize(in); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}
}

// Every YAML file of the repository goes through and comes out with the same text.
func TestColorizeKeepsEveryYAMLOfTheRepository(t *testing.T) {
	root := filepath.Join("..", "..")
	files := 0

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if name := info.Name(); name == ".git" || name == "node_modules" || name == "site" {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := filepath.Ext(path); ext != ".yaml" && ext != ".yml" {
			return nil
		}

		data, err := os.ReadFile(path) //nolint:gosec // a test that reads the source of this repository
		if err != nil {
			return err
		}
		files++
		if got := strip(colorize(string(data))); got != string(data) {
			t.Errorf("%s: the text changed", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 5 {
		t.Fatalf("only %d YAML files were found, so the walk did not reach the repository", files)
	}
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name       string
		noColor    bool
		noColorEnv string
		term       string
		terminal   bool
		want       bool
	}{
		{name: "a terminal", term: "xterm-256color", terminal: true, want: true},
		{name: "a pipe or a file", term: "xterm-256color", terminal: false},
		{name: "--no-color", noColor: true, term: "xterm-256color", terminal: true},
		{name: "NO_COLOR=1", noColorEnv: "1", term: "xterm-256color", terminal: true},
		{name: "NO_COLOR set to anything", noColorEnv: "false", term: "xterm-256color", terminal: true},
		{name: "a dumb terminal", term: "dumb", terminal: true},
		{name: "a terminal with no TERM", term: "", terminal: true, want: true},
	}

	for _, c := range cases {
		if got := decide(c.noColor, c.noColorEnv, c.term, c.terminal); got != c.want {
			t.Errorf("%s: colored = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestYAMLIsPlainUnlessEnabled(t *testing.T) {
	before := enabled
	defer func() { enabled = before }()

	enabled = false
	if got := YAML(sample); got != sample {
		t.Error("the text was changed with the colors off")
	}

	enabled = true
	if got := YAML(sample); got == sample || !strings.Contains(got, key) {
		t.Error("the text was not colored with the colors on")
	}
}

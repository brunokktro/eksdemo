package cmd

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/demo"
	"github.com/spf13/cobra"
)

// readmeDemos returns the demos of the README: the first column of its demo tables, with the heading above each.
func readmeDemos(t *testing.T) (names, categories []string) {
	t.Helper()
	data, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start, end := strings.Index(text, "\n## Demo recipes"), strings.Index(text, "\n## Why `eksdemo`?")
	if start < 0 || end < start {
		t.Fatal("the README has no section 'Demo recipes' before 'Why eksdemo?'")
	}

	row := regexp.MustCompile(`^\| ([^|]+?) \|`)
	category := ""
	for _, line := range strings.Split(text[start:end], "\n") {
		if strings.HasPrefix(line, "### ") {
			category = strings.TrimPrefix(line, "### ")
			continue
		}
		m := row.FindStringSubmatch(line)
		if m == nil || m[1] == "Demo" || strings.HasPrefix(m[1], "---") {
			continue
		}
		names, categories = append(names, m[1]), append(categories, category)
	}

	return names, categories
}

// The README is the page for people and pkg/demo is the same list for an agent. A demo added to one and not to
// the other would be a demo that the MCP server does not know, or one that nobody can read about.
func TestDemosAreTheOnesOfTheReadme(t *testing.T) {
	demos, err := demo.All()
	if err != nil {
		t.Fatal(err)
	}
	names, categories := readmeDemos(t)

	var gotNames, gotCategories []string
	for _, d := range demos {
		gotNames, gotCategories = append(gotNames, d.Name), append(gotCategories, d.Category)
	}
	if !reflect.DeepEqual(gotNames, names) {
		t.Errorf("names, in order:\n demos.yaml %q\n README     %q", gotNames, names)
	}
	if !reflect.DeepEqual(gotCategories, categories) {
		t.Errorf("categories, in order:\n demos.yaml %q\n README     %q", gotCategories, categories)
	}
}

func find(t *testing.T, words []string) *cobra.Command {
	t.Helper()
	var plain []string
	for _, w := range words {
		if strings.HasPrefix(w, "-") {
			break
		}
		plain = append(plain, w)
	}
	cmd, _, err := rootCmd.Find(plain)
	if err != nil || cmd == rootCmd {
		return nil
	}

	return cmd
}

// Every step of every demo is a command that exists, with flags that exist. A demo that names an application
// that was renamed would fail only when somebody runs it.
func TestEveryStepOfEveryDemoIsARealCommand(t *testing.T) {
	demos, err := demo.All()
	if err != nil {
		t.Fatal(err)
	}

	for _, d := range demos {
		for n, step := range d.Steps {
			words := step.Run
			if step.Install != "" {
				words = append([]string{"install"}, strings.Fields(step.Install)...)
				if un := find(t, append([]string{"uninstall"}, strings.Fields(step.Install)...)); un == nil || !un.Runnable() {
					t.Errorf("%s, step %d: there is no 'eksdemo uninstall %s'", d.ID, n+1, step.Install)
				}
			}
			cmd := find(t, words)
			if cmd == nil || !cmd.Runnable() {
				t.Errorf("%s, step %d: 'eksdemo %s' is not a command", d.ID, n+1, strings.Join(words, " "))
				continue
			}

			flags := step.Args
			if step.Install == "" {
				flags = step.Run
			}
			for _, a := range flags {
				name := strings.SplitN(strings.TrimLeft(a, "-"), "=", 2)[0]
				switch {
				case strings.HasPrefix(a, "--") && cmd.Flags().Lookup(name) == nil && cmd.InheritedFlags().Lookup(name) == nil:
					t.Errorf("%s, step %d: 'eksdemo %s' has no flag %s", d.ID, n+1, strings.Join(words, " "), a)
				case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && cmd.Flags().ShorthandLookup(name[:1]) == nil:
					t.Errorf("%s, step %d: 'eksdemo %s' has no flag %s", d.ID, n+1, strings.Join(words, " "), a)
				}
			}

			if len(step.Undo) > 0 {
				if undo := find(t, step.Undo); undo == nil || !undo.Runnable() {
					t.Errorf("%s, step %d: the undo 'eksdemo %s' is not a command", d.ID, n+1, strings.Join(step.Undo, " "))
				}
			}
		}
	}
}

// The page that says which demo runs on which kind of cluster is written from the registry. A demo that changes
// there and not on the page would tell a person one thing and an agent another. To write the table again:
// EKSDEMO_UPDATE_DOCS=1 go test ./cmd -run TestTheCompatibilityPage
func TestTheCompatibilityPage(t *testing.T) {
	const path, start, end = "../docs/compatibility.md", "<!-- compatibility:start -->\n", "<!-- compatibility:end -->"

	demos, err := demo.All()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	from, to := strings.Index(page, start), strings.Index(page, end)
	if from < 0 || to < from {
		t.Fatalf("%s has no table between its two markers", path)
	}

	want := demo.Compatibility(demos, "")
	if got := page[from+len(start) : to]; got != want {
		if os.Getenv("EKSDEMO_UPDATE_DOCS") == "" {
			t.Fatalf("the table of %s is not the one of pkg/demo/demos.yaml. Write it again with: "+
				"EKSDEMO_UPDATE_DOCS=1 go test ./cmd -run TestTheCompatibilityPage", path)
		}
		// A page of the documentation, in the repository: it is read by anyone, as the other pages are.
		if err := os.WriteFile(path, []byte(page[:from+len(start)]+want+page[to:]), 0o644); err != nil { //nolint:gosec
			t.Fatal(err)
		}
		t.Logf("wrote the table of %s again: %d demos", path, len(demos))
	}

	// Every tutorial that the table links to is a page of docs/.
	for _, d := range demos {
		if d.Tutorial == "" {
			continue
		}
		page, _, _ := strings.Cut(d.Tutorial, "#")
		if _, err := os.Stat("../docs/" + strings.TrimSuffix(page, "/") + ".md"); err != nil {
			t.Errorf("the demo %q links to a tutorial that is not in docs/: %v", d.ID, err)
		}
	}
}

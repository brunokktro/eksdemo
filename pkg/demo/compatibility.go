package demo

import (
	"fmt"
	"strings"
)

// The kinds of cluster of the compatibility table, in the order of its columns.
var kinds = []string{NodeGroups, AutoMode}

// RunsOn reports whether the demo is meant for that kind of cluster.
func (d Demo) RunsOn(kind string) bool {
	return d.Cluster == AnyCluster || d.Cluster == kind
}

// CheckedOn reports whether the demo was run on a real cluster of that kind, and passed.
func (d Demo) CheckedOn(kind string) bool {
	for _, k := range d.Checked {
		if k == kind {
			return true
		}
	}

	return false
}

// The words of a cell of the table. They are words, not marks or colors: a table that says yes and no with a
// color alone cannot be read by everyone.
const (
	cellRun    = "Yes, run"
	cellNotRun = "Yes, not run yet"
	cellNo     = "No"
)

func cell(d Demo, kind string) string {
	switch {
	case !d.RunsOn(kind):
		return cellNo
	case d.CheckedOn(kind):
		return cellRun
	default:
		return cellNotRun
	}
}

// Compatibility is the table of which demo runs on which kind of cluster, as Markdown: one row per demo, in the
// order of the README. site is the address of the website, for the links to the tutorials, and can be empty for
// links relative to the page.
func Compatibility(demos []Demo, site string) string {
	var b strings.Builder
	b.WriteString("| Demo | Category | EKS with node groups | EKS Auto Mode | Note |\n|---|---|---|---|---|\n")

	for _, d := range demos {
		name := d.Name
		if d.Tutorial != "" {
			name = fmt.Sprintf("[%s](%s%s)", d.Name, site, tutorialPage(d.Tutorial, site))
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", name, d.Category, cell(d, NodeGroups), cell(d, AutoMode), d.ClusterNote)
	}

	return b.String()
}

// tutorialPage is the tutorial as a link: the directory of the page on the website, or its Markdown file when the
// link is relative to another page of docs/.
func tutorialPage(tutorial, site string) string {
	if site != "" {
		return tutorial
	}

	// "argo-rollouts/#let-the-metric-decide" is the page argo-rollouts.md, at that heading.
	page, anchor, found := strings.Cut(tutorial, "#")
	link := strings.TrimSuffix(page, "/") + ".md"
	if found {
		link += "#" + anchor
	}

	return link
}

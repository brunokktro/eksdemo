package defaultcluster

import (
	"strings"
	"testing"
)

func TestPick(t *testing.T) {
	const region = "us-east-2"

	cases := []struct {
		name     string
		clusters []string
		current  string
		removes  bool
		want     string
		why      string
		err      []string
	}{
		{name: "no cluster", err: []string{"no cluster in us-east-2", "eksdemo create cluster", "--region"}},
		{name: "no cluster, a delete", removes: true, err: []string{"no cluster in us-east-2"}},

		{name: "one cluster", clusters: []string{"blue"}, want: "blue", why: "the only one in us-east-2"},
		{name: "one cluster, a delete", clusters: []string{"blue"}, removes: true, want: "blue", why: "the only one in us-east-2"},
		{name: "one cluster, the context is of another place", clusters: []string{"blue"}, current: "",
			want: "blue", why: "the only one in us-east-2"},

		{name: "two clusters, the context is one of them", clusters: []string{"green", "blue"}, current: "green",
			want: "green", why: "the current context of the kubeconfig (us-east-2 has 2 clusters)"},
		{name: "two clusters, the context is the other", clusters: []string{"green", "blue"}, current: "blue",
			want: "blue", why: "the current context of the kubeconfig (us-east-2 has 2 clusters)"},
		{name: "two clusters, no context of them", clusters: []string{"green", "blue"},
			err: []string{"2 clusters in us-east-2 (blue, green)", "none of them", "-c <cluster>", "eksdemo use-context"}},
		{name: "two clusters, the context is of a cluster that is not listed", clusters: []string{"green", "blue"},
			current: "red", err: []string{"2 clusters in us-east-2 (blue, green)", "none of them"}},

		{name: "two clusters, a delete, whatever the context", clusters: []string{"green", "blue"}, current: "green",
			removes: true, err: []string{"2 clusters in us-east-2 (blue, green)", "-c <cluster>", "only when the Region has one cluster"}},
		{name: "two clusters, a delete, no context", clusters: []string{"green", "blue"}, removes: true,
			err: []string{"2 clusters in us-east-2 (blue, green)"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, why, err := Pick(region, c.clusters, c.current, c.removes)

			if len(c.err) > 0 {
				if err == nil {
					t.Fatalf("chose %q, want an error with %q", got, c.err)
				}
				if got != "" || why != "" {
					t.Errorf("an error came with a cluster: %q, %q", got, why)
				}
				for _, part := range c.err {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("the error does not say %q:\n%s", part, err)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if got != c.want {
				t.Errorf("cluster = %q, want %q", got, c.want)
			}
			if why != c.why {
				t.Errorf("why = %q, want %q", why, c.why)
			}
		})
	}
}

// A delete with more than one cluster never falls back to the context: the message must not be the one of a
// context that was looked for and not found, which would tell the user to switch context and try again.
func TestPickDeleteNeverNamesTheContext(t *testing.T) {
	_, _, err := Pick("us-east-2", []string{"blue", "green"}, "blue", true)
	if err == nil {
		t.Fatal("a delete with two clusters chose one")
	}
	if strings.Contains(err.Error(), "use-context") || strings.Contains(err.Error(), "current context") {
		t.Errorf("the error of a delete points at the kubeconfig context:\n%s", err)
	}
}

func TestPickDoesNotChangeTheList(t *testing.T) {
	clusters := []string{"green", "blue"}
	if _, _, err := Pick("us-east-2", clusters, "green", false); err != nil {
		t.Fatal(err)
	}
	if clusters[0] != "green" || clusters[1] != "blue" {
		t.Errorf("the list of the caller was sorted in place: %v", clusters)
	}
}

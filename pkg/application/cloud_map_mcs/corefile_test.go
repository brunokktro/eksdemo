package cloud_map_mcs

import (
	"encoding/json"
	"strings"
	"testing"
)

// The Corefile that the coredns add-on has by default.
const defaultCorefile = `.:53 {
    errors
    health {
        lameduck 5s
      }
    ready
    kubernetes cluster.local in-addr.arpa ip6.arpa {
      pods insecure
      fallthrough in-addr.arpa ip6.arpa
    }
    prometheus :9153
    forward . /etc/resolv.conf
    cache 30
    loop
    reload
    loadbalance
}
`

func corefileOf(t *testing.T, values string) (corefile string, others map[string]any) {
	t.Helper()
	others = map[string]any{}
	if err := json.Unmarshal([]byte(values), &others); err != nil {
		t.Fatalf("the values are not JSON: %v\n%s", err, values)
	}
	corefile, _ = others["corefile"].(string)
	delete(others, "corefile")

	return corefile, others
}

// An add-on with its default configuration: the install adds one server block in front of the Corefile that is
// live, and the uninstall gives back values with no Corefile, which is the default one again.
func TestTheZoneOnAnAddonWithItsDefaultCorefile(t *testing.T) {
	for _, values := range []string{"", "{}", "null", `{"replicaCount": 3}`, "replicaCount: 3\n"} {
		with, err := valuesWithZone(values, defaultCorefile, "10.100.0.53")
		if err != nil {
			t.Fatal(err)
		}
		corefile, others := corefileOf(t, with)
		if !strings.HasSuffix(corefile, defaultCorefile) {
			t.Errorf("the Corefile of the cluster is not kept as it was:\n%s", corefile)
		}
		block := strings.TrimSuffix(corefile, defaultCorefile)
		for _, want := range []string{"clusterset.local:53 {", "    forward . 10.100.0.53\n", beginDefault + "\n", blockEnd + "\n"} {
			if !strings.Contains(block, want) {
				t.Errorf("the block has no %q:\n%s", want, block)
			}
		}
		if strings.Contains(values, "replicaCount") != (others["replicaCount"] == float64(3)) {
			t.Errorf("from %q, the other values are %v", values, others)
		}

		without, changed, err := valuesWithoutZone(with)
		if err != nil || !changed {
			t.Fatalf("changed %v, error %v", changed, err)
		}
		corefile, others = corefileOf(t, without)
		if corefile != "" {
			t.Errorf("after the uninstall the add-on has a Corefile of its own:\n%s", corefile)
		}
		if strings.Contains(values, "replicaCount") != (others["replicaCount"] == float64(3)) {
			t.Errorf("from %q, the other values after the uninstall are %v", values, others)
		}
	}
}

// An add-on that had a Corefile of its own gets it back, to the byte, and not the default one.
func TestTheZoneOnAnAddonWithACorefileOfItsOwn(t *testing.T) {
	own := strings.Replace(defaultCorefile, "cache 30", "cache 300", 1)
	values, _ := json.Marshal(map[string]any{"corefile": own, "replicaCount": 3})

	// The live Corefile is not what is kept when the add-on has one in its values.
	with, err := valuesWithZone(string(values), "not this one", "10.100.0.53")
	if err != nil {
		t.Fatal(err)
	}
	corefile, _ := corefileOf(t, with)
	if !strings.HasSuffix(corefile, own) || !strings.HasPrefix(corefile, beginCustom+"\n") {
		t.Errorf("the Corefile is:\n%s", corefile)
	}

	without, changed, err := valuesWithoutZone(with)
	if err != nil || !changed {
		t.Fatalf("changed %v, error %v", changed, err)
	}
	if corefile, others := corefileOf(t, without); corefile != own || others["replicaCount"] != float64(3) {
		t.Errorf("after the uninstall the Corefile is:\n%s\nand the other values %v", corefile, others)
	}
}

// A second install changes the address and nothing else: one block, and the uninstall still knows what the
// add-on had before the first install.
func TestASecondInstallKeepsOneBlock(t *testing.T) {
	own := strings.Replace(defaultCorefile, "cache 30", "cache 300", 1)
	for name, first := range map[string]string{"default": "", "own": `{"corefile": ` + string(mustJSON(own)) + `}`} {
		once, err := valuesWithZone(first, defaultCorefile, "10.100.0.53")
		if err != nil {
			t.Fatal(err)
		}
		twice, err := valuesWithZone(once, "the live Corefile, which has the block by now", "10.100.0.99")
		if err != nil {
			t.Fatal(err)
		}
		corefile, _ := corefileOf(t, twice)
		if strings.Count(corefile, blockBegin) != 1 || strings.Count(corefile, "forward . 10.100.0.99") != 1 || strings.Contains(corefile, "10.100.0.53") {
			t.Errorf("%s: after a second install the Corefile is:\n%s", name, corefile)
		}

		without, _, err := valuesWithoutZone(twice)
		if err != nil {
			t.Fatal(err)
		}
		corefile, _ = corefileOf(t, without)
		if want := map[string]string{"default": "", "own": own}[name]; corefile != want {
			t.Errorf("%s: after the uninstall the Corefile is:\n%s", name, corefile)
		}
	}
}

func mustJSON(v any) []byte {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}

	return out
}

func TestACorefileThatCannotGetTheZone(t *testing.T) {
	cases := map[string]struct{ values, live, want string }{
		"the zone is there, from somebody else": {live: "clusterset.local:53 {\n    forward . 10.0.0.1\n}\n" + defaultCorefile, want: "already has something for clusterset.local"},
		"the same, in the values of the add-on": {values: `{"corefile": "clusterset.local:53 {\n}\n"}`, live: defaultCorefile, want: "already has something for clusterset.local"},
		"no Corefile in the cluster":            {live: " \n", want: "no Corefile"},
		"values that are not values":            {values: "{not: [closed", live: defaultCorefile, want: "failed to read the configuration values"},
	}
	for name, c := range cases {
		if _, err := valuesWithZone(c.values, c.live, "10.100.0.53"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
	}
}

// An uninstall on a cluster where the install never reached the DNS step, or where somebody took the block out,
// changes nothing: the values come back as they are.
func TestNothingToTakeOut(t *testing.T) {
	for _, values := range []string{"", `{"replicaCount": 3}`, `{"corefile": ".:53 {\n}\n"}`,
		`{"corefile": "` + blockBegin + ` and no end\n.:53 {\n}\n"}`} {
		out, changed, err := valuesWithoutZone(values)
		if err != nil || changed || out != values {
			t.Errorf("from %q: %q, changed %v, error %v", values, out, changed, err)
		}
	}
	if _, _, err := valuesWithoutZone("{not: [closed"); err == nil {
		t.Error("values that cannot be read are no error")
	}
}

func TestSameValues(t *testing.T) {
	if !sameValues(`{"a": 1, "corefile": "x"}`, "corefile: x\na: 1\n") {
		t.Error("the same values in JSON and in YAML are not the same")
	}
	if sameValues(`{"corefile": "x"}`, `{"corefile": "y"}`) || sameValues("", `{"corefile": "y"}`) || sameValues("{not: [closed", "{not: [closed") {
		t.Error("values that differ, or that cannot be read, are the same")
	}
}

// What a person wrote above the block stays where it is when the block goes.
func TestTheUninstallKeepsWhatIsAboveTheBlock(t *testing.T) {
	with, err := valuesWithZone("", defaultCorefile, "10.100.0.53")
	if err != nil {
		t.Fatal(err)
	}
	corefile, _ := corefileOf(t, with)
	values := mustJSON(map[string]any{"corefile": "# a note of the team\n" + strings.Replace(corefile, beginDefault, beginCustom, 1)})

	without, changed, err := valuesWithoutZone(string(values))
	if err != nil || !changed {
		t.Fatalf("changed %v, error %v", changed, err)
	}
	if got, _ := corefileOf(t, without); got != "# a note of the team\n"+defaultCorefile {
		t.Errorf("after the uninstall the Corefile is:\n%s", got)
	}
}

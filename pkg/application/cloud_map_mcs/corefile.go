package cloud_map_mcs

import (
	"encoding/json"
	"fmt"
	"strings"

	"sigs.k8s.io/yaml"
)

// The zone of the Multi-Cluster Services API: a Service that is imported answers at
// <service>.<namespace>.svc.clusterset.local.
const zone = "clusterset.local"

// The lines around the block that the install adds to the Corefile of the cluster, so that the uninstall takes
// out that block and nothing else. The first one also says whether the add-on had a Corefile of its own before,
// which is what the uninstall gives back: that Corefile, or the default one of the add-on.
const (
	blockBegin   = "# eksdemo cloud-map-mcs-controller, begin."
	beginDefault = blockBegin + " Before this block the add-on had its default Corefile"
	beginCustom  = blockBegin + " Before this block the add-on had a Corefile of its own"
	blockEnd     = "# eksdemo cloud-map-mcs-controller, end"
)

// valuesWithZone returns the configuration values of the coredns add-on with a Corefile that sends the names of
// the cluster set to the CoreDNS at ip, the one with the multicluster plugin. Every other value stays, and so
// does the rest of the Corefile: the one of the values when the add-on has one of its own, and if not the one
// that is live in the cluster, which is the default of the add-on. Values that have the block already get it
// again with this address, so a second install changes nothing else.
func valuesWithZone(values, live, ip string) (string, error) {
	current, err := readValues(values)
	if err != nil {
		return "", err
	}

	rest, hadOwn := live, false
	if own, found := current["corefile"].(string); found {
		var hadBlock bool
		rest, hadOwn, hadBlock = withoutZone(own)
		if !hadBlock {
			hadOwn = true
		}
	}

	if strings.TrimSpace(rest) == "" {
		return "", fmt.Errorf("the cluster has no Corefile to add the zone %s to", zone)
	}
	if strings.Contains(rest, zone) {
		return "", fmt.Errorf("the Corefile of the cluster already has something for %s, which this install did not "+
			"put there. Two answers for one zone is not a demo: take it out first", zone)
	}

	begin := beginDefault
	if hadOwn {
		begin = beginCustom
	}
	current["corefile"] = fmt.Sprintf("%s\n%s:53 {\n    errors\n    cache 10\n    forward . %s\n}\n%s\n%s", begin, zone, ip, blockEnd, rest)

	return writeValues(current)
}

// valuesWithoutZone returns the configuration values of the add-on as they were before the install, and whether
// that is a change. Values with no block of the install come back as they are.
func valuesWithoutZone(values string) (out string, changed bool, err error) {
	current, err := readValues(values)
	if err != nil {
		return "", false, err
	}

	own, _ := current["corefile"].(string)
	rest, hadOwn, hadBlock := withoutZone(own)
	if !hadBlock {
		return values, false, nil
	}

	if hadOwn {
		current["corefile"] = rest
	} else {
		delete(current, "corefile")
	}
	out, err = writeValues(current)

	return out, true, err
}

// withoutZone returns the Corefile without the block of the install, whether the add-on had a Corefile of its
// own before the install, and whether there was a block at all.
func withoutZone(corefile string) (rest string, hadOwn, hadBlock bool) {
	start := strings.Index(corefile, blockBegin)
	if start < 0 {
		return corefile, false, false
	}
	end := strings.Index(corefile[start:], blockEnd)
	if end < 0 {
		return corefile, false, false
	}
	end += start + len(blockEnd)

	return corefile[:start] + strings.TrimPrefix(corefile[end:], "\n"), strings.HasPrefix(corefile[start:], beginCustom), true
}

// The configuration values of an add-on are JSON or YAML, or nothing.
func readValues(values string) (map[string]any, error) {
	current := map[string]any{}
	if strings.TrimSpace(values) == "" {
		return current, nil
	}
	if err := yaml.Unmarshal([]byte(values), &current); err != nil {
		return nil, fmt.Errorf("failed to read the configuration values of the coredns add-on: %w", err)
	}

	return current, nil
}

func writeValues(values map[string]any) (string, error) {
	out, err := json.Marshal(values)

	return string(out), err
}

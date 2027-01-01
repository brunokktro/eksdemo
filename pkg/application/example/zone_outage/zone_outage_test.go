package zone_outage

import (
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/fis_experiment"
	"github.com/brunokktro/eksdemo/pkg/template"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// vpc is a cluster with node groups in a VPC with a public and a private subnet in each of three zones, as
// `eksdemo create cluster` makes it.
func vpc(nat map[string]int, nodes map[string]int) layout {
	return layout{
		subnets: map[string][]string{
			"us-east-2a": {"arn:a-public", "arn:a-private"},
			"us-east-2b": {"arn:b-public", "arn:b-private"},
			"us-east-2c": {"arn:c-public", "arn:c-private"},
		},
		nat:     nat,
		nodes:   nodes,
		cluster: map[string]bool{"us-east-2a": true, "us-east-2b": true, "us-east-2c": true},
	}
}

// autoMode is the same cluster with EKS Auto Mode, which was created with the subnets of these zones.
func autoMode(l layout, zones ...string) layout {
	l.autoMode, l.cluster = true, map[string]bool{}
	for _, z := range zones {
		l.cluster[z] = true
	}

	return l
}

var (
	oneNAT     = map[string]int{"us-east-2a": 1}
	natPerZone = map[string]int{"us-east-2a": 1, "us-east-2b": 1, "us-east-2c": 1}
	everyZone  = map[string]int{"us-east-2a": 1, "us-east-2b": 1, "us-east-2c": 1}
)

func TestTheZoneThatGoesDown(t *testing.T) {
	twoZones := map[string]int{"us-east-2a": 2, "us-east-2c": 1}
	all := []string{"us-east-2a", "us-east-2b", "us-east-2c"}

	cases := []struct {
		name           string
		network        layout
		asked, created string
		want, wantErr  string
	}{
		// The VPC that the tool creates: one NAT gateway, in the first zone. That zone is not the first choice.
		{name: "one NAT gateway", network: vpc(oneNAT, everyZone), want: "us-east-2b"},
		// A NAT gateway in each zone: no zone depends on another, so the first one.
		{name: "a NAT gateway per zone", network: vpc(natPerZone, everyZone), want: "us-east-2a"},
		{name: "no NAT gateway", network: vpc(nil, everyZone), want: "us-east-2a"},
		// An outage of a zone with no node shows nothing, so a zone with no node is not a choice.
		{name: "nodes in two zones", network: vpc(oneNAT, twoZones), want: "us-east-2c"},
		{name: "nodes in two zones, a NAT gateway per zone", network: vpc(natPerZone, twoZones), want: "us-east-2a"},
		// One zone that goes down needs another that stays up, for the users to call from.
		{name: "nodes in one zone", network: vpc(oneNAT, map[string]int{"us-east-2c": 2}),
			wantErr: `needs two zones with nodes, one that goes down and one that stays up. Cluster "demo" has nodes in: us-east-2c`},
		{name: "no node", network: vpc(oneNAT, nil), wantErr: "needs two zones with nodes"},
		// A node with no zone label counts for no zone.
		{name: "nodes with no zone", network: vpc(oneNAT, map[string]int{"": 3}), wantErr: "needs two zones with nodes"},
		{name: "no subnet", network: layout{}, wantErr: "needs two zones with nodes"},

		// EKS Auto Mode brings the node to the Pod: a cluster with nothing running yet has every zone of its subnets.
		{name: "Auto Mode, no node yet", network: autoMode(vpc(oneNAT, nil), all...), want: "us-east-2b"},
		{name: "Auto Mode, one node", network: autoMode(vpc(oneNAT, map[string]int{"us-east-2c": 1}), all...), want: "us-east-2b"},
		// The cluster was created with the subnets of two of the three zones of the VPC: only those.
		{name: "Auto Mode, a cluster in two zones", network: autoMode(vpc(nil, nil), "us-east-2b", "us-east-2c"), want: "us-east-2b"},
		{name: "Auto Mode, a zone that is not of the cluster", network: autoMode(vpc(nil, nil), "us-east-2b", "us-east-2c"), asked: "us-east-2a",
			wantErr: `cannot run Pods in zone "us-east-2a". The zones where it can: us-east-2b, us-east-2c`},

		{name: "asked", network: vpc(oneNAT, everyZone), asked: "us-east-2a", want: "us-east-2a"},
		{name: "asked, not in the VPC", network: vpc(oneNAT, everyZone), asked: "us-east-2d",
			wantErr: `cannot run Pods in zone "us-east-2d". The zones where it can: us-east-2a, us-east-2b, us-east-2c`},
		{name: "asked, a zone with no node", network: vpc(oneNAT, twoZones), asked: "us-east-2b",
			wantErr: `cannot run Pods in zone "us-east-2b". The zones where it can: us-east-2a, us-east-2c`},

		// The experiments exist: their zone, whatever the others are now.
		{name: "created", network: vpc(oneNAT, everyZone), created: "us-east-2c", want: "us-east-2c"},
		{name: "created, the same asked", network: vpc(oneNAT, everyZone), asked: "us-east-2c", created: "us-east-2c", want: "us-east-2c"},
		{name: "created, another asked", network: vpc(oneNAT, everyZone), asked: "us-east-2b", created: "us-east-2c",
			wantErr: "created for zone us-east-2c, not us-east-2b. To change the zone: eksdemo uninstall example-zone-outage -c demo --delete-dependencies"},
		// The zone of the experiments has no node any more: an install would wait for a probe that cannot start.
		{name: "created, the zone has no node now", network: vpc(oneNAT, twoZones), created: "us-east-2b",
			wantErr: `cannot run Pods in zone "us-east-2b"`},
	}

	for _, c := range cases {
		got, err := chooseZone(c.network, c.asked, c.created, "demo")
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%s: the error is %v, want one with %q", c.name, err, c.wantErr)
			}

			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestWhatThePersonIsToldAboutTheNATGateway(t *testing.T) {
	network := vpc(oneNAT, everyZone)

	// The zone was chosen for them: which one was left out, and how to see that case.
	if note := natNote(network, "us-east-2b", false); !strings.Contains(note, "Not us-east-2a") || !strings.Contains(note, "--zone us-east-2a") {
		t.Errorf("a zone chosen by the tool: %q", note)
	}
	// They chose a zone that the others do not depend on: nothing to say.
	if note := natNote(network, "us-east-2b", true); note != "" {
		t.Errorf("their own choice of a zone with no NAT gateway: %q", note)
	}
	// The zone with the gateway, their choice or not: what goes down with it.
	for _, chosen := range []bool{true, false} {
		if note := natNote(network, "us-east-2a", chosen); !strings.Contains(note, "all of them go NotReady") {
			t.Errorf("the zone of the NAT gateway (chosen by the person: %v): %q", chosen, note)
		}
	}
	// A NAT gateway in each zone, or none: no zone depends on another.
	for _, nat := range []map[string]int{natPerZone, nil} {
		for _, zone := range []string{"us-east-2a", "us-east-2b"} {
			if note := natNote(vpc(nat, everyZone), zone, false); note != "" {
				t.Errorf("%d NAT gateways, zone %s: %q", len(nat), zone, note)
			}
		}
	}
}

func TestTheDurationAsFISWantsIt(t *testing.T) {
	good := map[time.Duration]string{time.Minute: "PT1M", 10 * time.Minute: "PT10M", 12 * time.Hour: "PT720M"}
	for d, want := range good {
		if got, err := fisDuration(d); err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", d, got, err, want)
		}
	}
	for _, d := range []time.Duration{0, 59 * time.Second, 90 * time.Second, 12*time.Hour + time.Minute, -time.Minute} {
		if got, err := fisDuration(d); err == nil {
			t.Errorf("%s was accepted as %q", d, got)
		}
	}
}

// objects returns the objects of the two releases, by kind and name.
func objects(t *testing.T, chaosMesh bool) map[string]map[string]any {
	t.Helper()
	options := NewApp().Options.(*Options)
	options.Version = options.LatestVersion("") // what the install command does before it renders
	options.Zone, options.ChaosMesh = "us-east-2b", chaosMesh
	options.ProbeZones = []string{"us-east-2a", "us-east-2b", "us-east-2c"}

	var out string
	for _, tmpl := range []string{probesTemplate, manifestTemplate} {
		rendered, err := (&template.TextTemplate{Template: tmpl}).Render(options)
		if err != nil {
			t.Fatal(err)
		}
		out += "\n" + rendered
	}

	found := map[string]map[string]any{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var o map[string]any
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("not valid YAML: %v\n%s", err, doc)
		}
		if o == nil {
			continue
		}
		name, _, _ := unstructured.NestedString(o, "metadata", "name")
		found[o["kind"].(string)+"/"+name] = o
	}

	return found
}

// The demo is the difference between the two applications, so each must be what it says: one that the
// scheduler has to spread over the zones, and one that it puts in the zone that goes down but may move.
func TestTheTwoApplications(t *testing.T) {
	found := objects(t, false)

	spread, _, _ := unstructured.NestedSlice(found["Deployment/web-spread"], "spec", "template", "spec", "topologySpreadConstraints")
	if len(spread) != 1 {
		t.Fatalf("web-spread has %d spread rules", len(spread))
	}
	rule := spread[0].(map[string]any)
	if rule["topologyKey"] != "topology.kubernetes.io/zone" || rule["whenUnsatisfiable"] != "DoNotSchedule" {
		t.Errorf("web-spread is not held to the zones: %v", rule)
	}

	affinity, _, _ := unstructured.NestedMap(found["Deployment/web-onezone"], "spec", "template", "spec", "affinity", "nodeAffinity")
	if _, required := affinity["requiredDuringSchedulingIgnoredDuringExecution"]; required {
		t.Error("web-onezone requires its zone: Kubernetes could not move its Pods when the zone is gone")
	}
	preferred, _, _ := unstructured.NestedSlice(affinity, "preferredDuringSchedulingIgnoredDuringExecution")
	if len(preferred) != 1 {
		t.Fatalf("web-onezone has %d preferences", len(preferred))
	}
	expressions, _, _ := unstructured.NestedSlice(preferred[0].(map[string]any), "preference", "matchExpressions")
	values, _, _ := unstructured.NestedStringSlice(expressions[0].(map[string]any), "values")
	if len(values) != 1 || values[0] != "us-east-2b" {
		t.Errorf("web-onezone prefers %v, want the zone that goes down", values)
	}

	for _, service := range []string{"web-spread", "web-onezone"} {
		if _, ok := found["Service/"+service]; !ok {
			t.Errorf("no Service %s for the probes to call", service)
		}
	}
}

// One probe for each zone, and each one requires its zone: a user in every zone, and on EKS Auto Mode a node
// in every zone before the applications are created. Its lines say the zone it is in.
func TestAProbeInEveryZone(t *testing.T) {
	found := objects(t, false)

	for _, zone := range []string{"us-east-2a", "us-east-2b", "us-east-2c"} {
		probe, ok := found["Deployment/probe-"+zone]
		if !ok {
			t.Errorf("no probe for %s", zone)
			continue
		}
		terms, _, _ := unstructured.NestedSlice(probe, "spec", "template", "spec", "affinity", "nodeAffinity",
			"requiredDuringSchedulingIgnoredDuringExecution", "nodeSelectorTerms")
		if len(terms) != 1 {
			t.Errorf("the probe of %s does not require a zone: it could run anywhere", zone)
			continue
		}
		expressions, _, _ := unstructured.NestedSlice(terms[0].(map[string]any), "matchExpressions")
		values, _, _ := unstructured.NestedStringSlice(expressions[0].(map[string]any), "values")
		if len(values) != 1 || values[0] != zone {
			t.Errorf("the probe of %s requires %v", zone, values)
		}
		containers, _, _ := unstructured.NestedSlice(probe, "spec", "template", "spec", "containers")
		env, _, _ := unstructured.NestedSlice(containers[0].(map[string]any), "env")
		if len(env) != 1 || env[0].(map[string]any)["name"] != "ZONE" || env[0].(map[string]any)["value"] != zone {
			t.Errorf("the lines of the probe of %s would say another zone: %v", zone, env)
		}
		labels, _, _ := unstructured.NestedStringMap(probe, "spec", "template", "metadata", "labels")
		if labels["app"] != "probe" {
			t.Errorf("`kubectl logs -l app=probe` would not read the probe of %s: %v", zone, labels)
		}
	}

	// The probes are installed first, and the install waits for them: without that the applications are
	// scheduled before EKS Auto Mode has a node in every zone, and none of their Pods is in the zone that goes
	// down (seen on 2026-12-31).
	sequence, ok := NewApp().Installer.(*installer.Sequence)
	if !ok || len(sequence.Installers) != 2 {
		t.Fatalf("the installer is %T", NewApp().Installer)
	}
	first, second := sequence.Installers[0].(*installer.ManifestInstaller), sequence.Installers[1].(*installer.ManifestInstaller)
	if first.AppName != "example-zone-outage-probes" || !first.Wait {
		t.Errorf("the first release is %s, waited for: %v", first.AppName, first.Wait)
	}
	if second.AppName != "example-zone-outage" || second.Wait {
		t.Errorf("the second release is %s, waited for: %v", second.AppName, second.Wait)
	}

	options := NewApp().Options.(*Options)
	options.Zone, options.ProbeZones = "us-east-2b", []string{"us-east-2a", "us-east-2b"}
	probes, err := first.ResourceTemplate.Render(options)
	if err != nil {
		t.Fatal(err)
	}
	apps, err := second.ResourceTemplate.Render(options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(probes, "name: probe-us-east-2a") || strings.Contains(probes, "name: web-") {
		t.Error("the release that is waited for is not the one of the probes, and of nothing else")
	}
	if !strings.Contains(apps, "name: web-spread") || !strings.Contains(apps, "name: web-onezone") || strings.Contains(apps, "name: probe-") {
		t.Error("the second release is not the one of the two applications, and of nothing else")
	}
}

// Chaos Mesh is not needed for the experiments of AWS, so its object is there only when it was asked for. And
// it is created paused: an install must not start a fault.
func TestTheChaosMeshFaultIsOptionalAndPaused(t *testing.T) {
	if _, ok := objects(t, false)["NetworkChaos/zone-partition"]; ok {
		t.Error("a NetworkChaos with no --chaos-mesh: the install fails on a cluster with no Chaos Mesh")
	}

	chaos, ok := objects(t, true)["NetworkChaos/zone-partition"]
	if !ok {
		t.Fatal("no NetworkChaos with --chaos-mesh")
	}
	annotations, _, _ := unstructured.NestedStringMap(chaos, "metadata", "annotations")
	if annotations["experiment.chaos-mesh.org/pause"] != "true" {
		t.Errorf("the fault starts with the install: %v", annotations)
	}
	nodes, _, _ := unstructured.NestedStringMap(chaos, "spec", "selector", "nodeSelectors")
	if nodes["topology.kubernetes.io/zone"] != "us-east-2b" {
		t.Errorf("the fault is not for the zone that goes down: %v", nodes)
	}
	namespaces, _, _ := unstructured.NestedStringSlice(chaos, "spec", "selector", "namespaces")
	if len(namespaces) != 1 || namespaces[0] != "zone-outage" {
		t.Errorf("the fault reaches Pods outside the demo: %v", namespaces)
	}
}

// The experiments are found by two tags, and the role may terminate the nodes of this cluster and no other.
func TestTheExperimentsOfTheCluster(t *testing.T) {
	out, err := (&template.TextTemplate{Template: experimentsTemplate}).Render(&resource.CommonOptions{
		Account: "123456789012", ClusterName: "demo", Partition: "aws", Region: "us-east-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	var stack map[string]any
	if err := yaml.Unmarshal([]byte(out), &stack); err != nil {
		t.Fatalf("not valid YAML: %v\n%s", err, out)
	}

	for logical, name := range map[string]string{"ZoneOutage": ZoneOutage, "HalfTheNodes": HalfTheNodes} {
		tags, _, _ := unstructured.NestedStringMap(stack, "Resources", logical, "Properties", "Tags")
		if tags[fis_experiment.ClusterTag] != "demo" || tags[fis_experiment.ExperimentTag] != name {
			t.Errorf("%s: `eksdemo create fis-experiment %s -c demo` would not find it: %v", logical, name, tags)
		}
	}

	nodes, _, _ := unstructured.NestedStringMap(stack, "Resources", "HalfTheNodes", "Properties", "Targets", "nodes", "ResourceTags")
	if len(nodes) != 1 || nodes["kubernetes.io/cluster/demo"] != "owned" {
		t.Errorf("the instances that are terminated are not the nodes of the cluster: %v", nodes)
	}

	// The policy is the second item of an !If: [the condition, the policy, nothing].
	policies, _, _ := unstructured.NestedSlice(stack, "Resources", "Role", "Properties", "Policies")
	choice, ok := policies[0].([]any)
	if !ok || len(choice) != 3 || choice[0] != "WithHalfTheNodes" {
		t.Fatalf("the permission to terminate does not depend on the experiment that needs it: %v", policies[0])
	}
	statements, _, _ := unstructured.NestedSlice(choice[1].(map[string]any), "PolicyDocument", "Statement")
	for _, s := range statements {
		statement := s.(map[string]any)
		if statement["Action"] != "ec2:TerminateInstances" {
			continue
		}
		tag, _, _ := unstructured.NestedString(statement, "Condition", "StringEquals", "aws:ResourceTag/kubernetes.io/cluster/demo")
		if tag != "owned" {
			t.Errorf("the role may terminate instances that are not nodes of the cluster: %v", statement)
		}

		return
	}
	t.Error("the role has no statement for ec2:TerminateInstances")
}

// On EKS Auto Mode the experiment that terminates nodes finds no node, so it is not created there, and it is the
// stack that leaves it out: the condition is on the template and on nothing else.
func TestHalfTheNodesIsNotCreatedOnAutoMode(t *testing.T) {
	for autoMode, want := range map[bool]string{false: "true", true: "false"} {
		got := parameters("us-east-2b", []string{"arn:b-public", "arn:b-private"}, "PT10M", 50, autoMode)
		if got["CreateHalfTheNodes"] != want {
			t.Errorf("EKS Auto Mode %v: CreateHalfTheNodes is %q, want %q", autoMode, got["CreateHalfTheNodes"], want)
		}
		if got["Zone"] != "us-east-2b" || got["SubnetArns"] != "arn:b-public,arn:b-private" || got["Duration"] != "PT10M" || got["Percent"] != "50" {
			t.Errorf("the other parameters: %v", got)
		}
	}

	out, err := (&template.TextTemplate{Template: experimentsTemplate}).Render(&resource.CommonOptions{
		Account: "123456789012", ClusterName: "demo", Partition: "aws", Region: "us-east-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	var stack map[string]any
	if err := yaml.Unmarshal([]byte(out), &stack); err != nil {
		t.Fatal(err)
	}
	if condition, _, _ := unstructured.NestedString(stack, "Resources", "HalfTheNodes", "Condition"); condition != "WithHalfTheNodes" {
		t.Errorf("half-the-nodes is created whatever the cluster is: condition %q", condition)
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(stack, "Resources", "ZoneOutage", "Condition"); found {
		t.Error("zone-outage depends on a condition: it works on both kinds of cluster")
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(stack, "Conditions", "WithHalfTheNodes"); !found {
		t.Error("the stack has no condition WithHalfTheNodes")
	}

	// The parameters that the install sends are the ones that the template declares, and none of them has the
	// name of a resource: CloudFormation refuses a template with a name used twice, and a parameter it does not
	// know (both seen on 2026-12-31, the first one on a real cluster).
	declared, _, _ := unstructured.NestedMap(stack, "Parameters")
	resources, _, _ := unstructured.NestedMap(stack, "Resources")
	sent := parameters("us-east-2b", nil, "PT10M", 50, false)
	if len(sent) != len(declared) {
		t.Errorf("the install sends %d parameters and the template declares %d", len(sent), len(declared))
	}
	for name := range sent {
		if _, ok := declared[name]; !ok {
			t.Errorf("the install sends the parameter %s, which the template does not declare", name)
		}
		if _, ok := resources[name]; ok {
			t.Errorf("%s is the name of a parameter and of a resource", name)
		}
	}
}

// The zone that takes the others down is the one of a NAT gateway that the VPC goes out through. One that no
// route points to, one that is not available, and a regional one, which is in no subnet, are not that.
func TestTheNATGatewaysThatTheVPCGoesOutThrough(t *testing.T) {
	zoneOf := map[string]string{"subnet-a": "us-east-2a", "subnet-b": "us-east-2b"}
	gateway := func(id, subnet string, state ec2types.NatGatewayState) ec2types.NatGateway {
		g := ec2types.NatGateway{NatGatewayId: awssdk.String(id), State: state}
		if subnet != "" {
			g.SubnetId = awssdk.String(subnet)
		}

		return g
	}
	routes := func(state ec2types.RouteState, gateways ...string) []ec2types.RouteTable {
		table := ec2types.RouteTable{Routes: []ec2types.Route{{GatewayId: awssdk.String("local")}}}
		for _, id := range gateways {
			table.Routes = append(table.Routes, ec2types.Route{NatGatewayId: awssdk.String(id), State: state})
		}

		return []ec2types.RouteTable{{}, table}
	}
	zonal := gateway("nat-zonal", "subnet-a", ec2types.NatGatewayStateAvailable)
	regional := gateway("nat-regional", "", ec2types.NatGatewayStateAvailable)

	cases := map[string]struct {
		gateways []ec2types.NatGateway
		tables   []ec2types.RouteTable
		want     map[string]int
	}{
		"what eksctl creates: one gateway, and every private subnet goes out through it": {
			gateways: []ec2types.NatGateway{zonal}, tables: routes(ec2types.RouteStateActive, "nat-zonal"),
			want: map[string]int{"us-east-2a": 1},
		},
		"a gateway in each zone": {
			gateways: []ec2types.NatGateway{zonal, gateway("nat-b", "subnet-b", ec2types.NatGatewayStateAvailable)},
			tables:   routes(ec2types.RouteStateActive, "nat-zonal", "nat-b"), want: map[string]int{"us-east-2a": 1, "us-east-2b": 1},
		},
		"the routes moved to a regional gateway, and the zonal one is still there": {
			gateways: []ec2types.NatGateway{zonal, regional}, tables: routes(ec2types.RouteStateActive, "nat-regional"),
			want: map[string]int{},
		},
		"a regional gateway alone": {
			gateways: []ec2types.NatGateway{regional}, tables: routes(ec2types.RouteStateActive, "nat-regional"), want: map[string]int{},
		},
		"a gateway that is being deleted": {
			gateways: []ec2types.NatGateway{gateway("nat-zonal", "subnet-a", ec2types.NatGatewayStateDeleting)},
			tables:   routes(ec2types.RouteStateActive, "nat-zonal"), want: map[string]int{},
		},
		"a route that goes nowhere": {
			gateways: []ec2types.NatGateway{zonal}, tables: routes(ec2types.RouteStateBlackhole, "nat-zonal"), want: map[string]int{},
		},
		"no route to a gateway at all": {
			gateways: []ec2types.NatGateway{zonal}, tables: routes(ec2types.RouteStateActive), want: map[string]int{},
		},
	}
	for name, c := range cases {
		got := natZones(c.gateways, c.tables, zoneOf)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		for zone, n := range c.want {
			if got[zone] != n {
				t.Errorf("%s: %v, want %v", name, got, c.want)
			}
		}
	}

	// With a regional gateway no zone is the one that the others go out through, so the install gives no note
	// about one and takes the first zone with nodes.
	network := layout{subnets: map[string][]string{"us-east-2a": {"a"}, "us-east-2b": {"b"}}, nodes: map[string]int{"us-east-2a": 1, "us-east-2b": 1},
		nat: natZones([]ec2types.NatGateway{zonal, regional}, routes(ec2types.RouteStateActive, "nat-regional"), zoneOf), cluster: map[string]bool{}}
	zone, err := chooseZone(network, "", "", "demo")
	if err != nil || zone != "us-east-2a" || natNote(network, zone, false) != "" {
		t.Errorf("zone %q, error %v, note %q", zone, err, natNote(network, zone, false))
	}
}

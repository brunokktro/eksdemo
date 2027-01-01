package multi_cluster_service

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"sigs.k8s.io/yaml"
)

// fake is an AWS Cloud Map with namespaces, their services, and the cluster of each endpoint of a service.
// Each call to ListInstances of a service takes the next list of its endpoints, and the last one stays.
type fake struct {
	namespaces []types.NamespaceSummary
	late       int                   // ListNamespaces answers with no namespace this many times first
	waited     int                   // how many times it did
	services   map[string][]string   // namespace id -> service names; the id of a service is "srv-<name>"
	endpoints  map[string][][]string // service id -> clusters of its endpoints, call after call
	failOn     string
	deleted    []string
}

func ns(id, name string, kind types.NamespaceType) types.NamespaceSummary {
	return types.NamespaceSummary{Id: awssdk.String(id), Name: awssdk.String(name), Type: kind}
}

func (f *fake) fail(call string) error {
	if f.failOn == call {
		return errors.New(call + " is denied")
	}

	return nil
}

func (f *fake) ListNamespaces() ([]types.NamespaceSummary, error) {
	if f.late > 0 {
		f.late--

		return nil, f.fail("ListNamespaces")
	}

	return f.namespaces, f.fail("ListNamespaces")
}

func (f *fake) ListServices(namespaceID string) ([]types.ServiceSummary, error) {
	out := []types.ServiceSummary{}
	for _, name := range f.services[namespaceID] {
		out = append(out, types.ServiceSummary{Id: awssdk.String("srv-" + name), Name: awssdk.String(name)})
	}

	return out, f.fail("ListServices")
}

func (f *fake) ListInstances(serviceID string) ([]types.InstanceSummary, error) {
	calls := f.endpoints[serviceID]
	if len(calls) == 0 {
		return nil, f.fail("ListInstances")
	}
	if len(calls) > 1 {
		f.endpoints[serviceID] = calls[1:]
	}
	out := []types.InstanceSummary{}
	for n, cluster := range calls[0] {
		out = append(out, types.InstanceSummary{Id: awssdk.String(fmt.Sprint(n)), Attributes: map[string]string{clusterAttribute: cluster}})
	}

	return out, f.fail("ListInstances")
}

func (f *fake) DeleteService(id string) error {
	f.deleted = append(f.deleted, "service "+id)

	return f.fail("DeleteService")
}

func (f *fake) DeleteNamespace(id string) error {
	f.deleted = append(f.deleted, "namespace "+id)

	return f.fail("DeleteNamespace")
}

func TestLeavingCloudMap(t *testing.T) {
	demo := []types.NamespaceSummary{ns("ns-dns", "mcs-demo", types.NamespaceTypeDnsPrivate), ns("ns-1", "mcs-demo", types.NamespaceTypeHttp), ns("ns-2", "shop", types.NamespaceTypeHttp)}

	cases := map[string]struct {
		cloud   *fake
		want    []string
		wantErr string
		waits   bool
	}{
		"the last cluster of the set: the service and the namespace go": {
			cloud: &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{}}}},
			want:  []string{"service srv-hello", "namespace ns-1"},
		},
		"the controller is still taking the endpoints out: wait, then both go": {
			waits: true,
			cloud: &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{"blue", "blue"}, {"blue"}, {}}}},
			want:  []string{"service srv-hello", "namespace ns-1"},
		},
		"another cluster still exports it: nothing goes": {
			waits: true,
			cloud: &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{"blue", "green"}, {"green", "green"}}}},
		},
		"another service in the namespace: the service goes, the namespace stays": {
			cloud: &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello", "cart"}}, endpoints: map[string][][]string{"srv-hello": {{}}}},
			want:  []string{"service srv-hello"},
		},
		"a namespace with services that are not the one of the example: nothing goes": {
			cloud: &fake{namespaces: demo, services: map[string][]string{"ns-1": {"cart"}}},
		},
		"a namespace that the controller left empty: it goes": {
			cloud: &fake{namespaces: demo, services: map[string][]string{}},
			want:  []string{"namespace ns-1"},
		},
		"a namespace that AWS Cloud Map is still creating when the uninstall looks: it goes once it is there": {
			waits: true,
			cloud: &fake{namespaces: demo, late: 3, services: map[string][]string{}},
			want:  []string{"namespace ns-1"},
		},
		"a namespace that never comes: nothing goes, and the uninstall does not wait for ever": {
			waits: true,
			cloud: &fake{namespaces: demo, late: 1000000, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{}}}},
		},
		"no HTTP namespace with the name: the one of another kind is not touched": {
			waits: true,
			cloud: &fake{namespaces: demo[:1], services: map[string][]string{"ns-dns": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{}}}},
		},
		"the endpoints of the cluster never go: an error, and nothing is deleted": {
			waits:   true,
			cloud:   &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{"blue"}}}},
			wantErr: `still has 1 endpoints of cluster "blue"`,
		},
		"the list of namespaces fails": {
			cloud: &fake{namespaces: demo, failOn: "ListNamespaces"}, wantErr: "ListNamespaces is denied",
		},
		"the list of services fails": {
			cloud: &fake{namespaces: demo, failOn: "ListServices"}, wantErr: "ListServices is denied",
		},
		"the list of endpoints fails": {
			cloud:   &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{}}}, failOn: "ListInstances"},
			wantErr: "ListInstances is denied",
		},
		"the delete of the service fails: the namespace is not tried": {
			cloud:   &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{}}}, failOn: "DeleteService"},
			want:    []string{"service srv-hello"},
			wantErr: "DeleteService is denied",
		},
		"the delete of the namespace fails": {
			cloud:   &fake{namespaces: demo, services: map[string][]string{"ns-1": {"hello"}}, endpoints: map[string][][]string{"srv-hello": {{}}}, failOn: "DeleteNamespace"},
			want:    []string{"service srv-hello", "namespace ns-1"},
			wantErr: "DeleteNamespace is denied",
		},
	}

	for name, c := range cases {
		start := time.Now()
		err := leave(c.cloud, "mcs-demo", "hello", "blue", waits{endpoints: 300 * time.Millisecond, namespace: 300 * time.Millisecond, interval: 50 * time.Millisecond})
		// What is there already is not waited for: only a case that waits for something takes an interval.
		if took := time.Since(start); !c.waits && took > 25*time.Millisecond {
			t.Errorf("%s: took %s, with nothing to wait for", name, took)
		}
		if (err == nil) != (c.wantErr == "") || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
			t.Errorf("%s: error %v, want %q", name, err, c.wantErr)
		}
		if strings.Join(c.cloud.deleted, ", ") != strings.Join(c.want, ", ") {
			t.Errorf("%s: deleted %v, want %v", name, c.cloud.deleted, c.want)
		}
	}
}

// The Service answers with the name of its cluster, it is exported, and the client asks for the name of the
// cluster set in the namespace of the install.
func TestTheManifest(t *testing.T) {
	app := NewApp()
	options := app.Options.(*Options)
	options.ClusterName, options.Namespace, options.Version, options.Replicas = "blue", "team-a", "7.1.0", 3

	out, err := app.Installer.(*installer.WithCleanup).Installer.(*installer.ManifestInstaller).ResourceTemplate.Render(options)
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[string]string{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var o struct {
			Kind     string
			Metadata struct{ Name, Namespace string }
		}
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("%v\n%s", err, doc)
		}
		if o.Metadata.Namespace != "team-a" {
			t.Errorf("%s %s is in the namespace %q", o.Kind, o.Metadata.Name, o.Metadata.Namespace)
		}
		kinds[o.Kind+"/"+o.Metadata.Name] = doc
	}

	if len(kinds) != 4 {
		t.Errorf("the manifest has %d objects, want a Deployment, its Service, its ServiceExport and the client", len(kinds))
	}
	if _, found := kinds["ServiceExport/"+serviceName]; !found {
		t.Errorf("the Service %q, which the uninstall takes out of AWS Cloud Map, is not exported", serviceName)
	}
	for object, want := range map[string]string{
		"Deployment/hello":  "value: blue\n",
		"Service/hello":     "targetPort: http",
		"Deployment/client": "http://hello.team-a.svc.clusterset.local/",
	} {
		if !strings.Contains(kinds[object], want) {
			t.Errorf("%s has no %q:\n%s", object, want, kinds[object])
		}
	}
	if !strings.Contains(kinds["Deployment/hello"], "replicas: 3\n") || !strings.Contains(kinds["Deployment/hello"], "podinfo:7.1.0\n") {
		t.Errorf("the Deployment is:\n%s", kinds["Deployment/hello"])
	}
}

func TestReplicasBelowZero(t *testing.T) {
	options := NewApp().Options.(*Options)
	options.Replicas = -1
	if err := options.PreInstall(); err == nil || !strings.Contains(err.Error(), "--replicas") {
		t.Errorf("the error is %v", err)
	}
}

func TestUntilNot(t *testing.T) {
	calls := 0
	gone := func() (bool, error) { calls++; return calls < 3, nil }
	if err := untilNot(gone, time.Second, time.Millisecond); err != nil || calls != 3 {
		t.Errorf("error %v after %d looks, want none after 3", err, calls)
	}

	never := func() (bool, error) { return true, nil }
	if err := untilNot(never, 20*time.Millisecond, time.Millisecond); err == nil || !strings.Contains(err.Error(), "waited 20ms") {
		t.Errorf("the error of a condition that stays true is %v", err)
	}

	broken := func() (bool, error) { return true, errors.New("no API server") }
	if err := untilNot(broken, time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), "no API server") {
		t.Errorf("the error of a condition that fails is %v", err)
	}
}

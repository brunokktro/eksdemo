package nopcommerce

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type object struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	StringData map[string]string `json:"stringData"`
	Data       map[string]string `json:"data"`
	Spec       struct {
		Type     string `json:"type"`
		Template struct {
			Spec struct {
				Containers []struct {
					Name  string   `json:"name"`
					Image string   `json:"image"`
					Args  []string `json:"args"`
					Env   []struct {
						Name  string `json:"name"`
						Value string `json:"value"`
					} `json:"env"`
				} `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
}

func render(t *testing.T, change func(*Options)) map[string]object {
	t.Helper()
	options := NewApp().Options.(*Options)
	// The install command does this when it builds the flags.
	options.IngressOptions = application.NewIngressOptions(false)
	options.AdminPassword = "s3cret"
	change(options)

	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}

	objects := map[string]object{}
	for _, doc := range strings.Split(out, "\n---\n") {
		var o object
		if err := yaml.Unmarshal([]byte(doc), &o); err != nil {
			t.Fatalf("not valid YAML: %v\n%s", err, doc)
		}
		if o.Kind == "" {
			continue
		}
		if o.Metadata.Namespace != "nopcommerce" {
			t.Errorf("%s/%s is in namespace %q, want nopcommerce", o.Kind, o.Metadata.Name, o.Metadata.Namespace)
		}
		objects[o.Kind+"/"+o.Metadata.Name] = o
	}

	return objects
}

func TestOnePodWithStoreDatabaseAndInstaller(t *testing.T) {
	objects := render(t, func(*Options) {})

	if len(objects) != 4 {
		t.Fatalf("got %d objects, want Secret, ConfigMap, Deployment and Service", len(objects))
	}

	containers := objects["Deployment/nopcommerce"].Spec.Template.Spec.Containers
	if len(containers) != 3 {
		t.Fatalf("got %d containers, want nopcommerce, postgres and install", len(containers))
	}

	want := map[string]string{
		"nopcommerce": "nopcommerceteam/nopcommerce:" + Version,
		"postgres":    "public.ecr.aws/docker/library/postgres:17",
		"install":     "public.ecr.aws/nginx/nginx:stable",
	}
	for _, c := range containers {
		if c.Image != want[c.Name] {
			t.Errorf("container %q uses image %q, want %q", c.Name, c.Image, want[c.Name])
		}
		// The database password is a sample value, so the database must not listen outside the Pod.
		if c.Name == "postgres" && strings.Join(c.Args, " ") != "-c listen_addresses=localhost" {
			t.Errorf("postgres args = %v, want it to listen on localhost only", c.Args)
		}
	}

	if got := objects["Service/nopcommerce"].Spec.Type; got != "ClusterIP" {
		t.Errorf("Service type = %q, want ClusterIP", got)
	}
}

func TestAdministratorComesFromTheFlags(t *testing.T) {
	objects := render(t, func(o *Options) {
		o.AdminEmail = "bruno@example.com"
		o.AdminPassword = `pass "with" quotes: and # signs`
	})

	secret := objects["Secret/nopcommerce"].StringData
	if secret["admin-email"] != "bruno@example.com" {
		t.Errorf("admin-email = %q", secret["admin-email"])
	}
	if secret["admin-password"] != `pass "with" quotes: and # signs` {
		t.Errorf("admin-password = %q, the password must reach the Secret unchanged", secret["admin-password"])
	}

	// The password must only be in the Secret, never in the script or in the Pod spec.
	script := objects["ConfigMap/nopcommerce-install"].Data["install.sh"]
	if strings.Contains(script, "with") && strings.Contains(script, "quotes") {
		t.Error("the administrator password is in the install script")
	}
	for _, field := range []string{
		"AdminEmail=$ADMIN_EMAIL", "AdminPassword=$ADMIN_PASSWORD", "DataProvider=3", "restartapplication",
		"touch /app-data/.eksdemo-installed",
		// With a host name that is not localhost, curl does not send the cookie of the form from its jar.
		`-H "Host: $STORE_HOST" -H "Cookie: $cookie"`,
	} {
		if !strings.Contains(script, field) {
			t.Errorf("install script does not have %q", field)
		}
	}
}

func TestStoreAddress(t *testing.T) {
	address := func(objects map[string]object) string {
		for _, c := range objects["Deployment/nopcommerce"].Spec.Template.Spec.Containers {
			if c.Name != "install" {
				continue
			}
			env := map[string]string{}
			for _, e := range c.Env {
				env[e.Name] = e.Value
			}
			return env["STORE_HOST"]
		}
		return ""
	}

	if got := address(render(t, func(*Options) {})); got != "localhost:8080" {
		t.Errorf("store address = %q, want the port-forward of the tutorial", got)
	}
	if got := address(render(t, func(o *Options) { o.IngressHost = "store.example.com" })); got != "store.example.com" {
		t.Errorf("store address = %q, want the host name of the Ingress", got)
	}
}

func TestDefaultsAreAccepted(t *testing.T) {
	for _, f := range NewApp().Flags {
		if err := f.ValidateFlag(nil, nil); err != nil {
			t.Errorf("flag %q refuses its default: %v", f.GetName(), err)
		}
	}
}

func TestExposure(t *testing.T) {
	public := render(t, func(o *Options) { o.Public = true })
	if got := public["Service/nopcommerce"].Spec.Type; got != "LoadBalancer" {
		t.Errorf("--public: Service type = %q, want LoadBalancer", got)
	}

	ingress := render(t, func(o *Options) { o.IngressHost = "store.example.com" })
	if _, found := ingress["Ingress/nopcommerce"]; !found {
		t.Error("--ingress-host: no Ingress")
	}
	if got := ingress["Service/nopcommerce"].Spec.Type; got != "ClusterIP" {
		t.Errorf("--ingress-host: Service type = %q, want ClusterIP behind the Ingress", got)
	}
}

// Found on a real cluster: the home page had images and a logo link on "http://localhost/", because the
// first request to the store came from the install script and from the readiness probe, and nopCommerce
// keeps the host name of the first visitor in its cache.
func TestNothingOpensAPageBeforeTheUser(t *testing.T) {
	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(func() *Options {
		o := NewApp().Options.(*Options)
		o.IngressOptions = application.NewIngressOptions(false)
		o.AdminPassword = "s3cret"
		o.IngressHost = "store.example.com"
		return o
	}())
	if err != nil {
		t.Fatal(err)
	}

	// On a real cluster, X-Forwarded-Proto on the form made nopCommerce refuse it, and with its proxy
	// setting the store never answered through the load balancer.
	for _, forbidden := range []string{`"$U/"`, "localhost/login", "wget", `-H "X-Forwarded-Proto`, "HostingConfig__UseProxy"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("the manifest has %q, which broke the store on a real cluster", forbidden)
		}
	}
	for _, wanted := range []string{
		"nc -z localhost 80",
		"alb.ingress.kubernetes.io/healthcheck-path: /lib_npm/jquery/jquery.min.js",
	} {
		if !strings.Contains(out, wanted) {
			t.Errorf("the manifest does not have %q", wanted)
		}
	}
}

package gitea

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type values struct {
	FullnameOverride string `json:"fullnameOverride"`
	Image            struct {
		Tag string `json:"tag"`
	} `json:"image"`
	Strategy struct {
		Type string `json:"type"`
	} `json:"strategy"`
	PostgresqlHA  map[string]any `json:"postgresql-ha"`
	Postgresql    map[string]any `json:"postgresql"`
	ValkeyCluster map[string]any `json:"valkey-cluster"`
	Valkey        map[string]any `json:"valkey"`
	Persistence   struct {
		Enabled     bool           `json:"enabled"`
		Annotations map[string]any `json:"annotations"`
	} `json:"persistence"`
	Gitea struct {
		Admin struct {
			Username string `json:"username"`
			Password string `json:"password"`
		} `json:"admin"`
		Config map[string]map[string]any `json:"config"`
	} `json:"gitea"`
	Service struct {
		HTTP struct {
			Type        string            `json:"type"`
			ClusterIP   *string           `json:"clusterIP"`
			Annotations map[string]string `json:"annotations"`
		} `json:"http"`
	} `json:"service"`
	Ingress struct {
		Enabled     bool              `json:"enabled"`
		ClassName   string            `json:"className"`
		Annotations map[string]string `json:"annotations"`
		Hosts       []struct {
			Host string `json:"host"`
		} `json:"hosts"`
	} `json:"ingress"`
}

func render(t *testing.T, change func(*Options)) values {
	t.Helper()
	app := NewApp()
	o := app.Options.(*Options)
	o.IngressOptions = application.NewIngressOptions(false)
	o.Version, o.AdminPassword = "1.27.0", `p@ss: "word" #1`
	if change != nil {
		change(o)
	}
	out, err := (&template.TextTemplate{Template: valuesTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	var v values
	if err := yaml.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("the values are not YAML: %s\n%s", err, out)
	}
	return v
}

func TestOnePod(t *testing.T) {
	v := render(t, nil)

	for name, dep := range map[string]map[string]any{"postgresql-ha": v.PostgresqlHA, "postgresql": v.Postgresql, "valkey-cluster": v.ValkeyCluster, "valkey": v.Valkey} {
		if enabled, ok := dep["enabled"].(bool); !ok || enabled {
			t.Errorf("%s is not turned off: %v", name, dep)
		}
	}
	if v.Gitea.Config["database"]["DB_TYPE"] != "sqlite3" || v.Gitea.Config["cache"]["ADAPTER"] != "memory" ||
		v.Gitea.Config["session"]["PROVIDER"] != "memory" || v.Gitea.Config["queue"]["TYPE"] != "level" {
		t.Errorf("not the one Pod configuration: %v", v.Gitea.Config)
	}
	if v.Strategy.Type != "Recreate" || !v.Persistence.Enabled {
		t.Errorf("strategy %q, persistence %v", v.Strategy.Type, v.Persistence.Enabled)
	}
	// The key is there with no value, which is how a value of the chart is taken out.
	if keep, found := v.Persistence.Annotations["helm.sh/resource-policy"]; !found || keep != nil {
		t.Errorf("the chart still tells Helm to keep the volume claim: %v", v.Persistence.Annotations)
	}
	if v.FullnameOverride != "gitea" || v.Image.Tag != "1.27.0" {
		t.Errorf("name %q, tag %q", v.FullnameOverride, v.Image.Tag)
	}
	if v.Gitea.Admin.Username != "gitea_admin" || v.Gitea.Admin.Password != `p@ss: "word" #1` {
		t.Errorf("administrator: %+v", v.Gitea.Admin)
	}
}

func TestExposure(t *testing.T) {
	v := render(t, nil)
	if v.Service.HTTP.Type != "ClusterIP" || v.Service.HTTP.ClusterIP == nil || *v.Service.HTTP.ClusterIP != "" || len(v.Service.HTTP.Annotations) != 0 {
		t.Errorf("default Service: %+v", v.Service.HTTP)
	}
	if v.Ingress.Enabled {
		t.Error("an Ingress without --ingress-host")
	}
	if got := v.Gitea.Config["server"]["ROOT_URL"]; got != "http://gitea-http.gitea.svc.cluster.local:3000/" {
		t.Errorf("ROOT_URL = %v", got)
	}

	v = render(t, func(o *Options) { o.NLB, o.Internal = true, true })
	if v.Service.HTTP.Type != "LoadBalancer" || v.Service.HTTP.Annotations["service.beta.kubernetes.io/aws-load-balancer-scheme"] != "internal" {
		t.Errorf("internal NLB: %+v", v.Service.HTTP)
	}

	v = render(t, func(o *Options) { o.IngressHost, o.Namespace = "git.example.com", "scm" })
	if !v.Ingress.Enabled || v.Ingress.ClassName != "alb" || len(v.Ingress.Hosts) != 1 || v.Ingress.Hosts[0].Host != "git.example.com" ||
		v.Ingress.Annotations["alb.ingress.kubernetes.io/scheme"] != "internet-facing" || v.Service.HTTP.Type != "ClusterIP" {
		t.Errorf("ingress: %+v, service %+v", v.Ingress, v.Service.HTTP)
	}
	if got := v.Gitea.Config["server"]["ROOT_URL"]; got != "https://git.example.com/" {
		t.Errorf("ROOT_URL with an Ingress = %v", got)
	}

	o := &Options{}
	o.Namespace = "scm"
	if got := o.RootURL(); got != "http://gitea-http.scm.svc.cluster.local:3000/" {
		t.Errorf("ROOT_URL in another namespace = %q", got)
	}
}

func TestFlagsRefuse(t *testing.T) {
	app := NewApp()
	o := app.Options.(*Options)

	check := func(wantErr string) {
		t.Helper()
		var failed error
		for _, f := range app.Flags {
			if err := f.ValidateFlag(nil, nil); err != nil {
				failed = err
			}
		}
		if wantErr == "" && failed != nil {
			t.Errorf("unexpected error: %v", failed)
		}
		if wantErr != "" && (failed == nil || !strings.Contains(failed.Error(), wantErr)) {
			t.Errorf("error = %v, want it to contain %q", failed, wantErr)
		}
	}

	o.AdminPassword = "short"
	check("8 or more")
	o.AdminPassword = "long-enough"
	check("")
	o.AdminUser = "admin"
	check("keeps for itself")
}

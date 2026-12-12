package dotnet

import (
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type deployment struct {
	Spec struct {
		Replicas                int `json:"replicas"`
		ProgressDeadlineSeconds int `json:"progressDeadlineSeconds"`
		Template                struct {
			Spec struct {
				NodeSelector map[string]string `json:"nodeSelector"`
				Containers   []struct {
					Image string `json:"image"`
				} `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
}

func render(t *testing.T, change func(*Options)) (deployment, string) {
	t.Helper()
	options := NewApp().Options.(*Options)
	// The install command does this when it builds the flags.
	options.IngressOptions = application.NewIngressOptions(false)
	change(options)

	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(options)
	if err != nil {
		t.Fatal(err)
	}

	var d deployment
	for i, doc := range strings.Split(out, "\n---\n") {
		var any map[string]interface{}
		if err := yaml.Unmarshal([]byte(doc), &any); err != nil {
			t.Fatalf("document %d is not valid YAML: %v\n%s", i, err, doc)
		}
		if any["kind"] == "Deployment" {
			if err := yaml.Unmarshal([]byte(doc), &d); err != nil {
				t.Fatal(err)
			}
		}
	}

	return d, out
}

func TestImageFollowsTheNodes(t *testing.T) {
	tests := []struct {
		name         string
		change       func(*Options)
		wantImage    string
		wantSelector map[string]string
	}{
		{
			name:         "default is Linux on any architecture",
			change:       func(*Options) {},
			wantImage:    "mcr.microsoft.com/dotnet/samples:aspnetapp-10.0",
			wantSelector: map[string]string{"kubernetes.io/os": "linux"},
		},
		{
			name:         "Graviton",
			change:       func(o *Options) { o.Arch = "arm64" },
			wantImage:    "mcr.microsoft.com/dotnet/samples:aspnetapp-10.0",
			wantSelector: map[string]string{"kubernetes.io/os": "linux", "kubernetes.io/arch": "arm64"},
		},
		{
			name:      "Windows Server 2022",
			change:    func(o *Options) { o.OS = "windows" },
			wantImage: "mcr.microsoft.com/dotnet/samples:aspnetapp-10.0",
			wantSelector: map[string]string{
				"kubernetes.io/os":                 "windows",
				"node.kubernetes.io/windows-build": "10.0.20348",
			},
		},
		{
			name:      "Windows Server 2025",
			change:    func(o *Options) { o.OS = "windows"; o.WindowsVersion = "2025" },
			wantImage: "mcr.microsoft.com/dotnet/samples:aspnetapp-11.0",
			wantSelector: map[string]string{
				"kubernetes.io/os":                 "windows",
				"node.kubernetes.io/windows-build": "10.0.26100",
			},
		},
		{
			name:         "the Windows version is ignored on Linux",
			change:       func(o *Options) { o.WindowsVersion = "2025" },
			wantImage:    "mcr.microsoft.com/dotnet/samples:aspnetapp-10.0",
			wantSelector: map[string]string{"kubernetes.io/os": "linux"},
		},
	}

	for _, tt := range tests {
		d, _ := render(t, tt.change)

		if got := d.Spec.Template.Spec.Containers[0].Image; got != tt.wantImage {
			t.Errorf("%s: image = %q, want %q", tt.name, got, tt.wantImage)
		}

		got := d.Spec.Template.Spec.NodeSelector
		if len(got) != len(tt.wantSelector) {
			t.Errorf("%s: nodeSelector = %v, want %v", tt.name, got, tt.wantSelector)
		}
		for k, v := range tt.wantSelector {
			if got[k] != v {
				t.Errorf("%s: nodeSelector[%q] = %q, want %q", tt.name, k, got[k], v)
			}
		}
	}
}

func TestWindowsGetsALongerDeadline(t *testing.T) {
	linux, _ := render(t, func(*Options) {})
	if linux.Spec.ProgressDeadlineSeconds != 0 {
		t.Errorf("Linux progressDeadlineSeconds = %d, want the default", linux.Spec.ProgressDeadlineSeconds)
	}

	windows, _ := render(t, func(o *Options) { o.OS = "windows" })
	if windows.Spec.ProgressDeadlineSeconds != 1800 {
		t.Errorf("Windows progressDeadlineSeconds = %d, want 1800", windows.Spec.ProgressDeadlineSeconds)
	}
}

func TestExposure(t *testing.T) {
	_, private := render(t, func(*Options) {})
	if !strings.Contains(private, "type: ClusterIP") || strings.Contains(private, "kind: Ingress") {
		t.Errorf("default must be a ClusterIP Service and no Ingress:\n%s", private)
	}

	_, public := render(t, func(o *Options) { o.Public = true })
	if !strings.Contains(public, "type: LoadBalancer") {
		t.Errorf("--public must create a Service of type LoadBalancer:\n%s", public)
	}

	_, ingress := render(t, func(o *Options) { o.IngressHost = "dotnet.example.com" })
	if !strings.Contains(ingress, "kind: Ingress") || !strings.Contains(ingress, "host: dotnet.example.com") {
		t.Errorf("--ingress-host must create an Ingress for the host:\n%s", ingress)
	}
}

// Found on a real cluster: a flag with a list of choices and an empty default refuses its own default.
func TestDefaultsAreAccepted(t *testing.T) {
	for _, f := range NewApp().Flags {
		if err := f.ValidateFlag(nil, nil); err != nil {
			t.Errorf("flag %q refuses its default: %v", f.GetName(), err)
		}
	}
}

func TestUnknownArchIsRejected(t *testing.T) {
	app := NewApp()
	app.Options.(*Options).Arch = "riscv64"

	for _, f := range app.Flags {
		if f.GetName() == "arch" && f.ValidateFlag(nil, nil) == nil {
			t.Error("--arch riscv64 must be rejected")
		}
	}
}

func TestArmOnWindowsIsRejected(t *testing.T) {
	app := NewApp()
	options := app.Options.(*Options)
	options.OS, options.Arch = "windows", "arm64"

	for _, f := range app.Flags {
		if f.GetName() != "arch" {
			continue
		}
		if err := f.ValidateFlag(nil, nil); err == nil {
			t.Error("--arch arm64 with --os windows must be rejected")
		}
		return
	}
	t.Fatal("no arch flag")
}

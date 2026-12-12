package agent_sandbox

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
)

// Docs:    https://agent-sandbox.sigs.k8s.io
// GitHub:  https://github.com/kubernetes-sigs/agent-sandbox
// Version: Latest is v1.0.14 (as of 2026-12-12)

// agent-sandbox is published as one manifest per release, not as a Helm chart.
const manifestURL = "https://github.com/kubernetes-sigs/agent-sandbox/releases/download/%s/sandbox-with-extensions.yaml"

func NewApp() *application.Application {
	return &application.Application{
		Command: cmd.Command{
			Name:        "agent-sandbox",
			Description: "Kubernetes SIG agent-sandbox: Sandbox API, warm pools and claims for AI agent workloads",
			Aliases:     []string{"agentsandbox"},
		},

		Installer: &installer{},

		Options: &application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "v1.0.14",
				Previous: "v1.0.10",
			},
			DisableNamespaceFlag:      true,
			DisableServiceAccountFlag: true,
			Namespace:                 "agent-sandbox-system",
		},
	}
}

// installer applies the release manifest, which holds the namespace, the custom resource definitions and the
// controller. The manifest is too large for a Helm release secret, so it is applied the way kubectl does.
type installer struct {
	dryRun bool
}

func (i *installer) Install(options application.Options) error {
	url := fmt.Sprintf(manifestURL, options.Common().Version)

	if i.dryRun {
		fmt.Println("\nManifest Installer Dry Run:")
		fmt.Printf("kubectl apply -f %s\n", url)
		return nil
	}

	if err := kubernetes.CreateResources(options.KubeContext(), url); err != nil {
		return err
	}
	fmt.Printf("Installed agent-sandbox %s from %s\n", options.Common().Version, url)

	return nil
}

func (i *installer) Uninstall(options application.Options) error {
	o := options.Common()
	if o.Version == "" {
		o.Version = o.LatestVersion("")
	}
	url := fmt.Sprintf(manifestURL, o.Version)

	manifest, err := download(url)
	if err != nil {
		return err
	}

	fmt.Printf("Deleting what %s created, with every Sandbox, warm pool and claim in the cluster\n", url)

	return kubernetes.DeleteResources(options.KubeContext(), manifest)
}

func (i *installer) SetDryRun() {
	i.dryRun = true
}

func (i *installer) Type() application.InstallerType {
	return application.ManifestInstaller
}

func download(url string) (string, error) {
	client := &http.Client{Timeout: 60 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to download %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to download %s: %s", url, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", url, err)
	}

	return string(body), nil
}

package rancher

import (
	"context"
	"fmt"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs:    https://ranchermanager.docs.rancher.com/getting-started/installation-and-upgrade/install-upgrade-on-a-kubernetes-cluster/rancher-on-amazon-eks
// GitHub:  https://github.com/rancher/rancher
// Helm:    https://github.com/rancher/rancher/tree/main/chart
// Repo:    https://hub.docker.com/r/rancher/rancher
// Version: Latest is chart 2.16.0, Rancher v2.16.0 (as of 2026-12-12). The chart refuses Kubernetes 1.38 and later.

// Rancher needs a host name of its own. For a demo, the DNS name of the load balancer of the ingress controller
// is enough: it exists before Rancher is installed, and Rancher issues its own certificate for it. A browser
// warns about that certificate, because no public authority signed it.

type Options struct {
	application.ApplicationOptions

	BootstrapPassword string
	Hostname          string
	IngressClass      string
	LoadBalancer      string
	Replicas          int
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "2.16.0",
				Latest:        "v2.16.0",
				PreviousChart: "2.15.3",
				Previous:      "v2.15.3",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "cattle-system",
		},
		IngressClass: "nginx",
		LoadBalancer: "ingress-nginx/ingress-nginx-controller",
		Replicas:     1,
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "rancher",
			Description: "Rancher, Multi-Cluster Kubernetes Management",
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "bootstrap-pass",
					Description: "password of the first login of the admin user",
					Required:    true,
					Shorthand:   "P",
				},
				Option: &options.BootstrapPassword,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "hostname",
					Description: "host name of Rancher (default is the DNS name of the load balancer of the ingress controller)",
					Shorthand:   "I",
				},
				Option: &options.Hostname,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "ingress-class",
					Description: "name of the IngressClass of the ingress controller",
				},
				Option: &options.IngressClass,
			},
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "load-balancer",
					Description: "Service of the ingress controller, as namespace/name, whose load balancer gives the default host name",
				},
				Option: &options.LoadBalancer,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "number of replicas for the deployment",
				},
				Option: &options.Replicas,
			},
		},

		Installer: &rancherInstaller{
			HelmInstaller: installer.HelmInstaller{
				ChartName:     "rancher",
				ReleaseName:   "rancher",
				RepositoryURL: "https://releases.rancher.com/server-charts/stable",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
			},
		},

		Options: options,
	}
}

// rancherInstaller is the Helm installer plus a note at uninstall. Rancher installs other Helm releases, about
// a hundred custom resource definitions and a dozen namespaces next to its own release, and the uninstall of
// the chart removes only part of them.
type rancherInstaller struct {
	installer.HelmInstaller
}

const leftAfterUninstall = `
Rancher is removed. What the uninstall of its chart leaves in the cluster: the namespaces and the custom
resource definitions that Rancher created (names with "cattle" and "fleet") and the Helm releases "fleet-crd"
and "rancher-turtles". With Rancher 2.16.0 the uninstall also ends with the error "job rancher-post-delete
failed": the job of the chart that removes those components fails on the Turtles one.

To remove the rest, run the cleanup job that Rancher publishes, which takes about 7 minutes:
  kubectl create -f https://raw.githubusercontent.com/rancher/rancher-cleanup/v1.1.1/deploy/rancher-cleanup.yaml
  kubectl -n kube-system wait job/cleanup-job --for=condition=complete --timeout=20m
  kubectl delete -f https://raw.githubusercontent.com/rancher/rancher-cleanup/v1.1.1/deploy/rancher-cleanup.yaml
  kubectl delete namespace cattle-local-user-passwords cattle-ui-plugin-system
Read https://github.com/rancher/rancher-cleanup first: the job deletes everything Rancher manages.
For a demo cluster, "eksdemo delete cluster" removes it all.
`

// The job that the chart of Rancher runs after its release is deleted fails with Rancher 2.16.0, also with a
// plain "helm uninstall". By then the release is gone, so the uninstall did what it is for: it ends without an
// error, and says what happened. An uninstall that ends with an error stops whoever runs it in a sequence, such
// as the cleanup of a demo, with the ingress controller and cert-manager still to remove.
const postDeleteJobFailed = "job rancher-post-delete failed"

func (i *rancherInstaller) Uninstall(options application.Options) error {
	err := i.HelmInstaller.Uninstall(options)
	fmt.Print(leftAfterUninstall)

	if err != nil && strings.Contains(err.Error(), postDeleteJobFailed) {
		fmt.Printf("The release of Rancher is deleted. The job that its chart runs afterwards failed, which is known "+
			"for this version: %v\n", err)
		return nil
	}

	return err
}

// What a dry run prints for the host name when the cluster has no load balancer to read it from.
const hostnamePlaceholder = "<dns-name-of-the-load-balancer>"

var crdGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

// PreInstall checks what Rancher needs before Helm runs: cert-manager, which issues the certificate, and a host
// name. A missing one fails the install minutes later, with a pod that never becomes ready.
func (o *Options) PreInstall() error {
	if o.DryRun {
		if o.Hostname == "" {
			o.Hostname = o.loadBalancerHostname()
		}
		if o.Hostname == "" {
			o.Hostname = hostnamePlaceholder
		}
		return nil
	}

	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if _, err := dynamicClient.Resource(crdGVR).Get(context.Background(), "certificates.cert-manager.io", metav1.GetOptions{}); err != nil {
		return fmt.Errorf("cert-manager is not installed, and Rancher needs it to issue its certificate. "+
			"Install it with: eksdemo install cert-manager -c %s", o.ClusterName)
	}

	if o.Hostname != "" {
		return nil
	}

	o.Hostname = o.loadBalancerHostname()
	if o.Hostname == "" {
		return fmt.Errorf("the Service %q has no load balancer to take the host name of Rancher from. "+
			"Install the ingress controller with: eksdemo install ingress nginx -c %s\n"+
			"and wait for `kubectl -n ingress-nginx get service` to show an EXTERNAL-IP, "+
			"or name another Service with --load-balancer, or give a host name with --hostname",
			o.LoadBalancer, o.ClusterName)
	}
	fmt.Printf("Host name of Rancher: %s (the load balancer of Service %q)\n", o.Hostname, o.LoadBalancer)

	return nil
}

// loadBalancerHostname returns the DNS name of the load balancer of the ingress controller, or "" without one.
func (o *Options) loadBalancerHostname() string {
	namespace, name, found := strings.Cut(o.LoadBalancer, "/")
	if !found {
		return ""
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return ""
	}

	service, err := client.CoreV1().Services(namespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		return ""
	}

	for _, ingress := range service.Status.LoadBalancer.Ingress {
		if ingress.Hostname != "" {
			return ingress.Hostname
		}
	}

	return ""
}

func (o *Options) PostInstall(name string, res []*resource.Resource) error {
	if o.DryRun {
		return nil
	}

	fmt.Printf("\nRancher is starting at https://%s\n"+
		"It answers a few minutes after the install. The first login is the user \"admin\" with the bootstrap password.\n"+
		"The browser warns about the certificate when no public authority signed it, as with the default host name.\n",
		o.Hostname)

	return o.ApplicationOptions.PostInstall(name, res)
}

const valuesTemplate = `---
hostname: {{ .Hostname }}
rancherImageTag: {{ .Version }}
replicas: {{ .Replicas }}
bootstrapPassword: {{ .BootstrapPassword | quote }}
ingress:
  ingressClassName: {{ .IngressClass }}
  tls:
    # Rancher issues the certificate with its own certificate authority, through cert-manager
    source: rancher
`

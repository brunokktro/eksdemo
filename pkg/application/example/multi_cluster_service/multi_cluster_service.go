package multi_cluster_service

import (
	"context"
	"fmt"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs: https://github.com/aws/aws-cloud-map-mcs-controller-for-k8s
// Docs: https://github.com/kubernetes/enhancements/tree/master/keps/sig-multicluster/1645-multi-cluster-services-api
// Repo: ghcr.io/stefanprodan/podinfo

// The Service that the example exports. Its endpoints are in AWS Cloud Map under this name, in a namespace with
// the name of the Kubernetes namespace.
const serviceName = "hello"

type Options struct {
	application.ApplicationOptions

	Replicas int
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "mcs-demo",
		},
		Replicas: 2,
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "multi-cluster-service",
			Description: "A Service exported to the other clusters of a cluster set, and a client that shows which cluster answers",
			Aliases:     []string{"multicluster", "mcs"},
		},

		Flags: cmd.Flags{
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "replicas",
					Description: "Pods of the exported Service in this cluster",
				},
				Option: &options.Replicas,
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.ManifestInstaller{
				AppName:          "example-multi-cluster-service",
				ResourceTemplate: &template.TextTemplate{Template: manifestTemplate},
			},
			After: leaveCloudMap,
		},

		Options: options,
	}
}

// PreInstall stops on a cluster with no controller: the ServiceExport of the example is an object of its API.
func (o *Options) PreInstall() error {
	if o.Replicas < 0 {
		return fmt.Errorf("--replicas is a number of Pods, 0 or more: got %d", o.Replicas)
	}

	check := &core.CheckResourceManager{
		DryRun:   o.DryRun,
		Name:     "Multi-Cluster Services API",
		Message:  "the example exports a Service with the Multi-Cluster Services API: please install \"cloud-map-mcs-controller\" first",
		Group:    "multicluster.x-k8s.io",
		Resource: "serviceexports",
		Version:  "v1alpha1",
	}

	return check.Create(&resource.CommonOptions{KubeContext: o.KubeContext()})
}

var serviceExports = schema.GroupVersionResource{Group: "multicluster.x-k8s.io", Version: "v1alpha1", Resource: "serviceexports"}

// leaveCloudMap runs after the uninstall. The controller takes the endpoints of this cluster out of AWS Cloud Map
// when the ServiceExport goes, and only then lets the ServiceExport go: the uninstall waits for that, so the
// controller can be uninstalled right after it. What stays in AWS Cloud Map is the service and its namespace,
// which the controller created and never deletes. They go when no cluster has an endpoint in them any more, so
// the last cluster of the set to uninstall the example leaves nothing.
func leaveCloudMap(options application.Options) error {
	o := options.Common()

	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return err
	}
	exported := func() (bool, error) {
		_, err := client.Resource(serviceExports).Namespace(o.Namespace).Get(context.Background(), serviceName, metav1.GetOptions{})
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return false, nil
		}

		return true, err
	}
	if err := untilNot(exported, 2*time.Minute, 2*time.Second); err != nil {
		return fmt.Errorf("the ServiceExport %q of the namespace %q is still there: %w. The controller is what lets it "+
			"go: is \"cloud-map-mcs-controller\" running on the cluster?", serviceName, o.Namespace, err)
	}

	return leave(aws.NewServiceDiscoveryClient(), o.Namespace, serviceName, o.ClusterName, waits{
		endpoints: 2 * time.Minute, namespace: 45 * time.Second, interval: 5 * time.Second,
	})
}

// untilNot waits until the condition is false. An error of the condition ends the wait.
func untilNot(condition func() (bool, error), timeout, interval time.Duration) error {
	for deadline := time.Now().Add(timeout); ; time.Sleep(interval) {
		still, err := condition()
		if err != nil {
			return err
		}
		if !still {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("waited %s", timeout)
		}
	}
}

// The Service answers with the name of its cluster, which is what the client prints: one line a second with the
// cluster that answered, or "failed". The client asks for the name of the cluster set, so the answer can come
// from any cluster that exports the Service.
const manifestTemplate = `---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: hello
  namespace: {{ .Namespace }}
spec:
  replicas: {{ .Replicas }}
  selector:
    matchLabels:
      app: hello
  template:
    metadata:
      labels:
        app: hello
    spec:
      containers:
      - name: podinfo
        image: ghcr.io/stefanprodan/podinfo:{{ .Version }}
        env:
        - name: PODINFO_UI_MESSAGE
          value: {{ .ClusterName }}
        ports:
        - name: http
          containerPort: 9898
        readinessProbe:
          httpGet:
            path: /readyz
            port: http
          periodSeconds: 2
        resources:
          requests:
            cpu: 50m
            memory: 32Mi
---
apiVersion: v1
kind: Service
metadata:
  name: hello
  namespace: {{ .Namespace }}
spec:
  selector:
    app: hello
  ports:
  - port: 80
    targetPort: http
---
apiVersion: multicluster.x-k8s.io/v1alpha1
kind: ServiceExport
metadata:
  name: hello
  namespace: {{ .Namespace }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: client
  namespace: {{ .Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: client
  template:
    metadata:
      labels:
        app: client
    spec:
      containers:
      - name: client
        image: public.ecr.aws/docker/library/busybox:stable
        command:
        - sh
        - -c
        - |
          while true; do
            answer=$(wget -q -T 2 -O- http://hello.{{ .Namespace }}.svc.clusterset.local/ 2>/dev/null | grep '"message"' | cut -d'"' -f4)
            echo "$(date +%H:%M:%S) ${answer:-failed}"
            sleep 1
          done
        resources:
          requests:
            cpu: 10m
            memory: 16Mi
`

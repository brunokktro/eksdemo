package cloud_map_mcs

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs:    https://github.com/aws/aws-cloud-map-mcs-controller-for-k8s
// Docs:    https://github.com/kubernetes/enhancements/tree/master/keps/sig-multicluster/1645-multi-cluster-services-api
// Repo:    ghcr.io/aws/aws-cloud-map-mcs-controller-for-k8s
// Repo:    ghcr.io/aws/aws-cloud-map-mcs-controller-for-k8s/coredns-multicluster/coredns
// Version: Latest is v0.4.0 (as of 1/1/27)

// Version is the release of the controller that controller.yaml comes from.
const Version = "v0.4.0"

// The manifest of the release, as the project builds it:
//
//	kubectl kustomize "github.com/aws/aws-cloud-map-mcs-controller-for-k8s/config/controller_install_release?ref=v0.4.0"
//
// It is kept as it comes. What an EKS cluster needs on top is in the kustomization below, so a new release is a
// new file and a new Version.
//
//go:embed controller.yaml
var controllerManifest string

type Options struct {
	application.ApplicationOptions

	// The name of the cluster set. Clusters with the same name, in the same account and Region, share what
	// they export.
	ClusterSet string
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   Version,
				Previous: Version,
			},
			DisableNamespaceFlag:      true,
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "cloud-map-mcs-system",
			ServiceAccount:            "cloud-map-mcs-controller-manager",
		},
		ClusterSet: "eksdemo",
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "cloud-map-mcs-controller",
			Description: "AWS Cloud Map MCS Controller (a Service of one cluster answers in the others)",
			Aliases:     []string{"cloud-map-mcs", "cloudmap-mcs", "mcs"},
		},

		Dependencies: []*resource.Resource{
			irsa.NewResourceWithOptions(&irsa.IrsaOptions{
				CommonOptions: resource.CommonOptions{
					Name: "cloud-map-mcs-controller-irsa",
				},
				PolicyType: irsa.PolicyDocument,
				PolicyDocTemplate: &template.TextTemplate{
					Template: policyDocument,
				},
			}),
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "clusterset",
					Description: "cluster set that the cluster joins: clusters with the same one share the Services they export",
				},
				Option: &options.ClusterSet,
			},
		},

		// Three steps, in this order. The controller and the CoreDNS with the multicluster plugin, and the
		// install waits for them: the manifest has the definitions of the API, and the next step creates objects
		// of it. Then what says which cluster this is and which set it is in. Then the DNS of the cluster.
		// The uninstall goes the other way.
		Installer: &installer.Sequence{
			Installers: []application.Installer{
				&installer.ManifestInstaller{
					AppName:           "cloud-map-mcs-controller",
					ResourceTemplate:  &template.TextTemplate{Template: controllerManifest + "\n---\n" + dnsManifest},
					KustomizeTemplate: &template.TextTemplate{Template: kustomization},
					Wait:              true,
				},
				&installer.ManifestInstaller{
					AppName:          "cloud-map-mcs-clusterset",
					ResourceTemplate: &template.TextTemplate{Template: clusterSetManifest},
				},
				&clusterDNS{},
			},
		},

		Options: options,
	}
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// PreDependencies stops an install that cannot end well before it creates anything, and an uninstall that would
// leave endpoints of this cluster in AWS Cloud Map.
func (o *Options) PreDependencies(action application.Action) error {
	if action == application.Uninstall {
		return o.nothingExported()
	}

	if err := o.ApplicationOptions.PreDependencies(action); err != nil {
		return err
	}
	if !dnsLabel.MatchString(o.ClusterSet) {
		return fmt.Errorf("--clusterset is a name of lower case letters, digits and -, of at most 63: got %q", o.ClusterSet)
	}
	if application.IsAutoMode(o.Cluster) {
		return fmt.Errorf("cluster %q runs EKS Auto Mode, where CoreDNS is part of the nodes and has no Corefile to "+
			"add %s to, so a Pod would not resolve an imported Service. Use a cluster with node groups", o.ClusterName, zone)
	}

	_, err := aws.NewEKSClient().DescribeAddon(o.ClusterName, addonName)
	var notFound *ekstypes.ResourceNotFoundException
	if errors.As(err, &notFound) {
		return fmt.Errorf("cluster %q has no %s add-on. The install adds %s to the Corefile through the configuration "+
			"of the add-on, which is how a cluster that eksdemo or eksctl creates has CoreDNS", o.ClusterName, addonName, zone)
	}
	if err != nil {
		return fmt.Errorf("failed to describe the %s add-on: %w", addonName, err)
	}

	return nil
}

var serviceExports = schema.GroupVersionResource{Group: "multicluster.x-k8s.io", Version: "v1alpha1", Resource: "serviceexports"}

// nothingExported returns an error while the cluster exports a Service. The controller takes the endpoints of a
// Service out of AWS Cloud Map when its ServiceExport is deleted. Without the controller nobody does, and the
// other clusters of the set keep sending requests to Pods that may be gone.
func (o *Options) nothingExported() error {
	client, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return err
	}

	list, err := client.Resource(serviceExports).List(context.Background(), metav1.ListOptions{})
	if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
		// The API is not there: the controller is gone already, or was never installed.
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to list the Services that the cluster exports: %w", err)
	}

	names := []string{}
	for _, export := range list.Items {
		names = append(names, export.GetNamespace()+"/"+export.GetName())
	}

	return stillExported(names)
}

func stillExported(names []string) error {
	if len(names) == 0 {
		return nil
	}

	return fmt.Errorf("the cluster still exports %s. Delete the ServiceExport first, or uninstall the application "+
		"that has it: the controller is what takes its endpoints out of AWS Cloud Map", strings.Join(names, ", "))
}

// What the controller calls, and nothing else of AWS Cloud Map: it lists and creates HTTP namespaces and
// services, registers the endpoints of the exported Services, and discovers the ones of the other clusters.
const policyDocument = `
Version: "2012-10-17"
Statement:
- Effect: Allow
  Action:
  - servicediscovery:ListNamespaces
  - servicediscovery:ListServices
  - servicediscovery:ListOperations
  - servicediscovery:GetOperation
  - servicediscovery:CreateHttpNamespace
  - servicediscovery:CreateService
  - servicediscovery:RegisterInstance
  - servicediscovery:DeregisterInstance
  - servicediscovery:DiscoverInstances
  Resource: "*"
`

// What the manifest of the release needs on an EKS cluster. Its Namespace goes: Helm creates the namespace of
// the release. The controller gets the Region, which the release leaves empty, and the IAM role. And it runs on
// amd64 nodes, the one architecture its image is built for.
const kustomization = `---
resources:
- manifest.yaml
patches:
- patch: |-
    $patch: delete
    apiVersion: v1
    kind: Namespace
    metadata:
      name: {{ .Namespace }}
- patch: |-
    apiVersion: v1
    kind: ConfigMap
    metadata:
      name: cloud-map-mcs-aws-config
      namespace: {{ .Namespace }}
    data:
      AWS_REGION: {{ .Region }}
- patch: |-
    apiVersion: v1
    kind: ServiceAccount
    metadata:
      name: {{ .ServiceAccount }}
      namespace: {{ .Namespace }}
      annotations:
        {{ .IrsaAnnotation }}
- patch: |-
    apiVersion: apps/v1
    kind: Deployment
    metadata:
      name: cloud-map-mcs-controller-manager
      namespace: {{ .Namespace }}
    spec:
      template:
        spec:
          nodeSelector:
            kubernetes.io/arch: amd64
`

// The CoreDNS that answers for clusterset.local: the build of the project, which is CoreDNS 1.8.6 with the
// multicluster plugin. It serves that zone and nothing else, and only the CoreDNS of the cluster asks it.
// An imported Service has one address per cluster that exports it, and "loadbalance" gives them in another
// order at each answer. Without it every client takes the first one, which is always the same cluster.
const dnsManifest = `---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: coredns-multicluster
  namespace: cloud-map-mcs-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: cloud-map-mcs-coredns-multicluster
rules:
- apiGroups: [""]
  resources: [services, namespaces, endpoints, pods]
  verbs: [list, watch]
- apiGroups: [discovery.k8s.io]
  resources: [endpointslices]
  verbs: [list, watch]
- apiGroups: [multicluster.x-k8s.io]
  resources: [serviceimports]
  verbs: [list, watch]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: cloud-map-mcs-coredns-multicluster
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cloud-map-mcs-coredns-multicluster
subjects:
- kind: ServiceAccount
  name: coredns-multicluster
  namespace: cloud-map-mcs-system
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: coredns-multicluster
  namespace: cloud-map-mcs-system
data:
  Corefile: |
    clusterset.local:53 {
        errors
        health
        ready
        multicluster clusterset.local
        cache 10
        loadbalance
        reload
    }
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: coredns-multicluster
  namespace: cloud-map-mcs-system
spec:
  replicas: 2
  selector:
    matchLabels:
      app: coredns-multicluster
  template:
    metadata:
      labels:
        app: coredns-multicluster
    spec:
      serviceAccountName: coredns-multicluster
      containers:
      - name: coredns
        image: ghcr.io/aws/aws-cloud-map-mcs-controller-for-k8s/coredns-multicluster/coredns:v1.8.6
        args: ["-conf", "/etc/coredns/Corefile"]
        ports:
        - name: dns
          containerPort: 53
          protocol: UDP
        - name: dns-tcp
          containerPort: 53
          protocol: TCP
        readinessProbe:
          httpGet:
            path: /ready
            port: 8181
          periodSeconds: 5
        livenessProbe:
          httpGet:
            path: /health
            port: 8080
          initialDelaySeconds: 30
        resources:
          requests:
            cpu: 50m
            memory: 50Mi
          limits:
            memory: 170Mi
        securityContext:
          allowPrivilegeEscalation: false
          readOnlyRootFilesystem: true
          capabilities:
            add: [NET_BIND_SERVICE]
            drop: [ALL]
        volumeMounts:
        - name: config
          mountPath: /etc/coredns
          readOnly: true
      volumes:
      - name: config
        configMap:
          name: coredns-multicluster
---
apiVersion: v1
kind: Service
metadata:
  name: coredns-multicluster
  namespace: cloud-map-mcs-system
spec:
  selector:
    app: coredns-multicluster
  ports:
  - name: dns
    port: 53
    protocol: UDP
  - name: dns-tcp
    port: 53
    protocol: TCP
`

// The two properties that the controller reads: the name of this cluster, and the set it is in. An endpoint in
// AWS Cloud Map carries both, which is how a cluster knows the endpoints of its set and which ones are its own.
const clusterSetManifest = `---
apiVersion: about.k8s.io/v1alpha1
kind: ClusterProperty
metadata:
  name: cluster.clusterset.k8s.io
spec:
  value: {{ .ClusterName }}
---
apiVersion: about.k8s.io/v1alpha1
kind: ClusterProperty
metadata:
  name: clusterset.k8s.io
spec:
  value: {{ .ClusterSet }}
`

package zone_outage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/application/crossplane/core"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cloudformation"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/cloudformation_stack"
	"github.com/brunokktro/eksdemo/pkg/resource/fis_experiment"
	"github.com/brunokktro/eksdemo/pkg/template"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Docs: https://docs.aws.amazon.com/fis/latest/userguide/fis-actions-reference.html
//       https://docs.aws.amazon.com/fis/latest/userguide/getting-started-iam-service-role.html
//       https://chaos-mesh.org/docs/simulate-network-chaos-on-kubernetes/
// Repo: ghcr.io/stefanprodan/podinfo

// The names that a person starts the experiments by: eksdemo create fis-experiment <name> -c <cluster>.
const (
	ZoneOutage   = "zone-outage"
	HalfTheNodes = "half-the-nodes"

	// The dependency with the experiments. Its CloudFormation stack is eksdemo-<cluster>-<this name>.
	experimentsName = "zone-outage-experiments"

	// How long an uninstall waits for an experiment that it stopped to undo what it did.
	stopTimeout = 5 * time.Minute
)

type Options struct {
	application.ApplicationOptions

	Zone      string
	Duration  time.Duration
	Percent   int
	ChaosMesh bool

	// The zones that get a probe: every zone where the demo can run Pods.
	ProbeZones []string

	// The manager of the stack with the experiments. Its parameters are known only once the zone is chosen,
	// which needs the cluster, so they are set before the dependencies are created and not when the command is built.
	stack *cloudformation.ResourceManager
}

func NewApp() *application.Application {
	stack := &cloudformation.ResourceManager{
		Capabilities: []cftypes.Capability{cftypes.CapabilityCapabilityIam},
		Template: &template.TextTemplate{
			Template: experimentsTemplate,
		},
	}

	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				Latest:   "7.1.0",
				Previous: "7.0.0",
			},
			DisableServiceAccountFlag: true,
			Namespace:                 "zone-outage",
		},
		Duration: 10 * time.Minute,
		Percent:  50,
		stack:    stack,
	}

	return &application.Application{
		Command: cmd.Command{
			Parent:      "example",
			Name:        "zone-outage",
			Description: "A zone that goes off the network, or half of the nodes gone at once, and what the users of two applications see",
			Aliases:     []string{"zoneoutage", "az-outage"},
		},

		Dependencies: []*resource.Resource{
			{
				Options: &resource.CommonOptions{
					Name: experimentsName,
				},
				Manager: stack,
			},
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "zone",
					Description: "zone that goes down (default: one with nodes that the other zones do not go out through)",
				},
				Option: &options.Zone,
			},
			&cmd.DurationFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "duration",
					Description: "how long the zone stays off the network, in whole minutes",
				},
				Option: &options.Duration,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "percent",
					Description: "share of the nodes that the experiment " + HalfTheNodes + " terminates",
				},
				Option: &options.Percent,
			},
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "chaos-mesh",
					Description: "also create the same zone fault for Chaos Mesh, paused (needs \"chaos-mesh\" installed)",
				},
				Option: &options.ChaosMesh,
			},
		},

		// Two releases, in this order, and the first one waits until its Pods are ready. The probes ask for
		// their zone, so when they are ready every zone has a node, also on EKS Auto Mode, where a node comes
		// when a Pod needs it. Only then are the two applications created: the scheduler spreads over the zones
		// that have a node at that moment, and a preference for a zone with no node is a preference for nothing.
		Installer: &installer.Sequence{
			Installers: []application.Installer{
				&installer.ManifestInstaller{
					AppName:          "example-zone-outage-probes",
					ResourceTemplate: &template.TextTemplate{Template: probesTemplate},
					Wait:             true,
				},
				&installer.ManifestInstaller{
					AppName:          "example-zone-outage",
					ResourceTemplate: &template.TextTemplate{Template: manifestTemplate},
				},
			},
		},

		Options: options,
	}
}

// PreDependencies chooses the zone and sets the parameters of the experiments before they are created. On an
// uninstall it stops an experiment that is running and waits for it to end: AWS Fault Injection Service undoes
// what an action did with the role of the experiment, and that role is one of the dependencies that the
// uninstall may delete.
func (o *Options) PreDependencies(action application.Action) error {
	if action == application.Uninstall {
		return fis_experiment.StopRunning(o.ClusterName, stopTimeout)
	}

	if err := o.ApplicationOptions.PreDependencies(action); err != nil {
		return err
	}

	duration, err := fisDuration(o.Duration)
	if err != nil {
		return err
	}
	if o.Percent < 1 || o.Percent > 100 {
		return fmt.Errorf("--percent is a share of the nodes, from 1 to 100: got %d", o.Percent)
	}

	if o.ChaosMesh && !o.DryRun {
		check := &core.CheckResourceManager{
			Name:     "Chaos Mesh",
			Message:  "--chaos-mesh needs Chaos Mesh on the cluster: please install \"chaos-mesh\" first",
			Group:    "chaos-mesh.org",
			Resource: "networkchaos",
			Version:  "v1alpha1",
		}
		if err := check.Create(&resource.CommonOptions{KubeContext: o.KubeContext()}); err != nil {
			return err
		}
	}

	network, err := o.readLayout()
	if err != nil {
		return err
	}

	created, err := o.createdFor()
	if err != nil {
		return err
	}
	zone, err := chooseZone(network, o.Zone, created, o.ClusterName)
	if err != nil {
		return err
	}

	fmt.Printf("Zone that goes down: %s (subnets: %d, nodes: %d)\n", zone, len(network.subnets[zone]), network.nodes[zone])
	if created != "" {
		fmt.Println("The experiments of the cluster exist already and stay as they are. To change the zone, the duration " +
			"or the share of the nodes, uninstall with --delete-dependencies and install again")
	}
	if note := natNote(network, zone, o.Zone != "" || created != ""); note != "" {
		fmt.Println(note)
	}

	autoMode := network.autoMode
	if autoMode {
		fmt.Printf("Cluster %q runs EKS Auto Mode, so the experiment %s is not created: the instances of Auto Mode "+
			"are managed by EKS, and Amazon EC2 lets no one else terminate them, AWS Fault Injection Service included. "+
			"To lose half of the nodes there, delete half of the NodeClaims: kubectl delete nodeclaim <names> --wait=false\n",
			o.ClusterName, HalfTheNodes)
	}

	o.Zone = zone
	o.ProbeZones = network.usable()
	o.stack.Parameters = parameters(zone, network.subnets[zone], duration, o.Percent, autoMode)

	return nil
}

// parameters returns the parameters of the stack with the experiments. CreateHalfTheNodes says whether that experiment
// is created, and it is not on EKS Auto Mode, where it would start and fail with no target.
func parameters(zone string, subnets []string, duration string, percent int, autoMode bool) map[string]string {
	return map[string]string{
		"Zone":               zone,
		"SubnetArns":         strings.Join(subnets, ","),
		"Duration":           duration,
		"Percent":            strconv.Itoa(percent),
		"CreateHalfTheNodes": strconv.FormatBool(!autoMode),
	}
}

// readLayout reads what the choice of a zone needs: the subnets of the VPC of the cluster, the NAT gateways that
// its route tables send traffic to, by zone, and how many nodes each zone has. The nodes come from Kubernetes and not from EC2: the instances of
// EKS Auto Mode are hidden from a list of instances, and a node is a node whatever created it.
func (o *Options) readLayout() (layout, error) {
	network := layout{subnets: map[string][]string{}, nodes: map[string]int{}, nat: map[string]int{},
		cluster: map[string]bool{}, autoMode: application.IsAutoMode(o.Cluster)}

	if o.Cluster == nil || o.Cluster.ResourcesVpcConfig == nil {
		return network, fmt.Errorf("cluster %q has no VPC to read", o.ClusterName)
	}
	vpc := []ec2types.Filter{{Name: awssdk.String("vpc-id"), Values: []string{awssdk.ToString(o.Cluster.ResourcesVpcConfig.VpcId)}}}
	ec2 := aws.NewEC2Client()

	subnets, err := ec2.DescribeSubnets(vpc)
	if err != nil {
		return network, fmt.Errorf("failed to list the subnets of cluster %q: %w", o.ClusterName, err)
	}
	zoneOf := map[string]string{}
	for _, s := range subnets {
		zone := awssdk.ToString(s.AvailabilityZone)
		zoneOf[awssdk.ToString(s.SubnetId)] = zone
		network.subnets[zone] = append(network.subnets[zone], awssdk.ToString(s.SubnetArn))
	}
	for _, id := range o.Cluster.ResourcesVpcConfig.SubnetIds {
		network.cluster[zoneOf[id]] = true
	}

	gateways, err := ec2.DescribeNATGateways(vpc)
	if err != nil {
		return network, fmt.Errorf("failed to list the NAT gateways of cluster %q: %w", o.ClusterName, err)
	}
	tables, err := ec2.DescribeRouteTables(vpc)
	if err != nil {
		return network, fmt.Errorf("failed to list the route tables of cluster %q: %w", o.ClusterName, err)
	}
	network.nat = natZones(gateways, tables, zoneOf)

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return network, err
	}
	nodes, err := client.CoreV1().Nodes().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return network, fmt.Errorf("failed to list the nodes of cluster %q: %w", o.ClusterName, err)
	}
	for _, n := range nodes.Items {
		network.nodes[n.Labels["topology.kubernetes.io/zone"]]++
	}

	return network, nil
}

// createdFor returns the zone that the experiments of the cluster were created for, or nothing when the cluster
// has none yet. CloudFormation does not change a stack that exists, so a second install keeps that zone.
func (o *Options) createdFor() (string, error) {
	stackName := fmt.Sprintf("eksdemo-%s-%s", o.ClusterName, experimentsName)

	stacks, err := cloudformation_stack.NewGetter(aws.NewCloudformationClient()).GetStacks(stackName)
	if err != nil {
		var notFound resource.NotFoundError
		if errors.As(err, &notFound) {
			return "", nil
		}

		return "", err
	}

	for _, s := range stacks {
		for _, p := range s.Parameters {
			if awssdk.ToString(p.ParameterKey) == "Zone" {
				return awssdk.ToString(p.ParameterValue), nil
			}
		}
	}

	return "", nil
}

// The experiments of AWS Fault Injection Service, and the role that the service acts with.
//
// zone-outage takes the subnets of one zone off the network: FIS swaps their network ACL for one that denies
// everything, and puts the first one back when the time is up or the experiment is stopped. That is what a zone
// that is gone looks like from the other zones. The nodes of the zone keep running and see nothing but themselves.
//
// half-the-nodes terminates a share of the EC2 instances that are nodes of the cluster, all at the same moment.
// FIS finds them by the tag that every node of a cluster carries. It is not created on EKS Auto Mode, whose
// instances are managed by EKS, and there is no way around it from the account. Three things seen:
// the instances carry the tag but are hidden from a search of the instances of the account, so the experiment
// ended with "Target resolution returned empty set" (2026-12-31). With the ARN of an instance as the target,
// the experiment failed with "Not enough privileges to perform the required action". And a call to terminate
// one, with the administrator role of the account, is refused "with an explicit deny in a resource-based
// policy" (both 2027-01-01). What an account can do there is delete NodeClaims, which the tutorial shows.
// The permission to terminate goes with the experiment, so the role of an Auto Mode cluster does not have it.
//
// The role may change network ACLs, which is the managed policy that AWS keeps for this action, and may
// terminate instances with the tag of this cluster and no other. Only FIS can take the role, and only for an
// experiment of this account and Region.
const experimentsTemplate = `AWSTemplateFormatVersion: "2010-09-09"
Description: "eksdemo example-zone-outage: the experiments of AWS Fault Injection Service for cluster {{ .ClusterName }}"
Parameters:
  Zone:
    Type: String
  SubnetArns:
    Type: CommaDelimitedList
  Duration:
    Type: String
  Percent:
    Type: String
  CreateHalfTheNodes:
    Type: String
    AllowedValues: ["true", "false"]
Conditions:
  WithHalfTheNodes: !Equals [!Ref CreateHalfTheNodes, "true"]
Resources:
  Role:
    Type: AWS::IAM::Role
    Properties:
      AssumeRolePolicyDocument:
        Version: "2012-10-17"
        Statement:
        - Effect: Allow
          Principal:
            Service: fis.amazonaws.com
          Action: sts:AssumeRole
          Condition:
            StringEquals:
              "aws:SourceAccount": "{{ .Account }}"
            ArnLike:
              "aws:SourceArn": "arn:{{ .Partition }}:fis:{{ .Region }}:{{ .Account }}:experiment/*"
      ManagedPolicyArns:
      - arn:{{ .Partition }}:iam::aws:policy/service-role/AWSFaultInjectionSimulatorNetworkAccess
      Policies:
      - !If
        - WithHalfTheNodes
        - PolicyName: terminate-the-nodes-of-the-cluster
          PolicyDocument:
            Version: "2012-10-17"
            Statement:
            - Effect: Allow
              Action: ec2:TerminateInstances
              Resource: arn:{{ .Partition }}:ec2:{{ .Region }}:{{ .Account }}:instance/*
              Condition:
                StringEquals:
                  "aws:ResourceTag/kubernetes.io/cluster/{{ .ClusterName }}": owned
            - Effect: Allow
              Action: ec2:DescribeInstances
              Resource: "*"
        - !Ref AWS::NoValue
  ZoneOutage:
    Type: AWS::FIS::ExperimentTemplate
    Properties:
      Description: !Sub "Zone ${Zone} of cluster {{ .ClusterName }} is off the network: nothing goes into its subnets or out of them"
      RoleArn: !GetAtt Role.Arn
      StopConditions:
      - Source: none
      Targets:
        zone:
          ResourceType: aws:ec2:subnet
          ResourceArns: !Ref SubnetArns
          SelectionMode: ALL
      Actions:
        disrupt:
          ActionId: aws:network:disrupt-connectivity
          Parameters:
            duration: !Ref Duration
            scope: all
          Targets:
            Subnets: zone
      Tags:
        Name: eksdemo-{{ .ClusterName }}-` + ZoneOutage + `
        ` + fis_experiment.ClusterTag + `: {{ .ClusterName }}
        ` + fis_experiment.ExperimentTag + `: ` + ZoneOutage + `
  HalfTheNodes:
    Type: AWS::FIS::ExperimentTemplate
    Condition: WithHalfTheNodes
    Properties:
      Description: !Sub "${Percent}% of the nodes of cluster {{ .ClusterName }} are terminated at the same moment"
      RoleArn: !GetAtt Role.Arn
      StopConditions:
      - Source: none
      Targets:
        nodes:
          ResourceType: aws:ec2:instance
          ResourceTags:
            kubernetes.io/cluster/{{ .ClusterName }}: owned
          Filters:
          - Path: State.Name
            Values:
            - running
          SelectionMode: !Sub "PERCENT(${Percent})"
      Actions:
        terminate:
          ActionId: aws:ec2:terminate-instances
          Targets:
            Instances: nodes
      Tags:
        Name: eksdemo-{{ .ClusterName }}-` + HalfTheNodes + `
        ` + fis_experiment.ClusterTag + `: {{ .ClusterName }}
        ` + fis_experiment.ExperimentTag + `: ` + HalfTheNodes + `
`

// Two web applications. Their users are the probes, in a release of their own that is installed before this one.
//
// web-spread has six Pods and a rule that spreads them over the zones: what a team that planned for a zone
// outage runs. web-onezone has three Pods and a preference for the zone that goes down, so all of them are
// there: what a cluster with no rule about zones gives on a bad day. The preference is not a requirement, so
// Kubernetes may move the Pods to another zone, and how long it takes to do that is part of what the demo shows.
//
// With --chaos-mesh there is one more object, for the same fault at the level of the Pods: a NetworkChaos that
// cuts every Pod of this namespace on a node of the zone from the rest. It is created paused, and the fault
// starts when the pause annotation is taken away. The nodes stay Ready through it, so Kubernetes moves nothing.
const manifestTemplate = `---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web-spread
  namespace: {{ .Namespace }}
spec:
  replicas: 6
  selector:
    matchLabels:
      app: web-spread
  template:
    metadata:
      labels:
        app: web-spread
    spec:
      topologySpreadConstraints:
      - maxSkew: 1
        topologyKey: topology.kubernetes.io/zone
        whenUnsatisfiable: DoNotSchedule
        labelSelector:
          matchLabels:
            app: web-spread
      containers:
      - name: web
        image: ghcr.io/stefanprodan/podinfo:{{ .Version }}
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
            cpu: 20m
            memory: 32Mi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web-onezone
  namespace: {{ .Namespace }}
spec:
  replicas: 3
  selector:
    matchLabels:
      app: web-onezone
  template:
    metadata:
      labels:
        app: web-onezone
    spec:
      affinity:
        nodeAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            preference:
              matchExpressions:
              - key: topology.kubernetes.io/zone
                operator: In
                values:
                - {{ .Zone }}
      containers:
      - name: web
        image: ghcr.io/stefanprodan/podinfo:{{ .Version }}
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
            cpu: 20m
            memory: 32Mi
---
apiVersion: v1
kind: Service
metadata:
  name: web-spread
  namespace: {{ .Namespace }}
spec:
  type: ClusterIP
  selector:
    app: web-spread
  ports:
  - port: 80
    targetPort: http
---
apiVersion: v1
kind: Service
metadata:
  name: web-onezone
  namespace: {{ .Namespace }}
spec:
  type: ClusterIP
  selector:
    app: web-onezone
  ports:
  - port: 80
    targetPort: http
{{- if .ChaosMesh }}
---
apiVersion: chaos-mesh.org/v1alpha1
kind: NetworkChaos
metadata:
  name: zone-partition
  namespace: {{ .Namespace }}
  annotations:
    experiment.chaos-mesh.org/pause: "true"
spec:
  action: partition
  mode: all
  direction: both
  selector:
    namespaces:
    - {{ .Namespace }}
    nodeSelectors:
      topology.kubernetes.io/zone: {{ .Zone }}
{{- end }}
`

// The users: one probe in each zone, which calls both applications once a second and writes every ten seconds
// how many calls were answered and how many were not. The probes of the zones that stay up are the ones to read.
// Each one requires its zone. That puts a user in every zone whatever the scheduler would prefer, and on EKS
// Auto Mode it is what brings a node to every zone before the applications are created.
const probesTemplate = `{{- range $zone := .ProbeZones }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: probe-{{ $zone }}
  namespace: {{ $.Namespace }}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: probe
      zone: {{ $zone }}
  template:
    metadata:
      labels:
        app: probe
        zone: {{ $zone }}
    spec:
      affinity:
        nodeAffinity:
          requiredDuringSchedulingIgnoredDuringExecution:
            nodeSelectorTerms:
            - matchExpressions:
              - key: topology.kubernetes.io/zone
                operator: In
                values:
                - {{ $zone }}
      containers:
      - name: probe
        image: public.ecr.aws/docker/library/busybox:stable
        env:
        - name: ZONE
          value: {{ $zone }}
        command:
        - sh
        - -c
        - |
          call() { if wget -q -T 2 -O /dev/null http://$1/ 2>/dev/null; then echo ok; else echo failed; fi; }
          last=$(date +%s); so=0; sf=0; oo=0; of=0
          while true; do
            if [ "$(call web-spread)" = ok ]; then so=$((so+1)); else sf=$((sf+1)); fi
            if [ "$(call web-onezone)" = ok ]; then oo=$((oo+1)); else of=$((of+1)); fi
            now=$(date +%s)
            if [ $((now-last)) -ge 10 ]; then
              echo "$(date +%H:%M:%S) probe in $ZONE: web-spread answered=$so failed=$sf | web-onezone answered=$oo failed=$of"
              last=$now; so=0; sf=0; oo=0; of=0
            fi
            sleep 1
          done
        resources:
          requests:
            cpu: 10m
            memory: 16Mi
{{- end }}
`

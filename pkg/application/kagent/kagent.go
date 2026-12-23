package kagent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	corev1 "k8s.io/api/core/v1"
	api_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8s "k8s.io/client-go/kubernetes"
)

// Docs:    https://kagent.dev/docs
// GitHub:  https://github.com/kagent-dev/kagent
// Install: https://github.com/kagent-dev/kagent/blob/main/helm/README.md
// Version: Latest is kagent v1.1.0 (as of 12/23/26)

// The Secret with the Bedrock API key, and the key name that kagent reads for a bearer token.
const (
	keySecret     = "kagent-bedrock"
	keySecretName = "AWS_BEARER_TOKEN_BEDROCK"
)

type Options struct {
	application.ApplicationOptions

	BedrockModel string
	KeyHours     int
}

// kagent 1 is eight Helm releases in the right order, a PostgreSQL database and a set of certificate authorities:
// its own installer, the kagent CLI, does all of that. So this application does not repeat it. It runs
// "kagent install", the way cluster creation runs eksctl, and adds what the installer does not do for AWS: the
// agents answer with a model of Amazon Bedrock, through a short-term API key that eksdemo makes from your
// credentials. kagent 1.1.0 sends a bearer token to Bedrock and cannot sign with an IAM role.
func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DisableServiceAccountFlag: true,
			DisableVersionFlag:        true,
			Namespace:                 "kagent",
		},
		BedrockModel: "us.anthropic.claude-haiku-4-5-20251001-v1:0",
		KeyHours:     12,
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "kagent",
			Description: "CNCF framework for AI agents that operate the cluster, with a model of Amazon Bedrock",
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "bedrock-model",
					Description: "Amazon Bedrock model or inference profile that the agents use",
				},
				Option: &options.BedrockModel,
			},
			&cmd.IntFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "key-hours",
					Description: "hours the Bedrock API key works, 12 at most. " +
						"It also ends when the credentials you install with expire",
				},
				Option: &options.KeyHours,
			},
		},

		Installer: &cliInstaller{},

		Options: options,
	}
}

// cliInstaller installs with the kagent CLI. It is not a Helm or a manifest installer of eksdemo, so the flags
// of those do not apply to it.
type cliInstaller struct {
	dryRun bool
}

func (i *cliInstaller) SetDryRun() {
	i.dryRun = true
}

func (i *cliInstaller) Type() application.InstallerType {
	return application.ManifestInstaller
}

// chartValues are the Helm values of the kagent chart that make Bedrock the model of every agent. The chart has
// no Bedrock entry of its own: any entry under "providers" becomes the default ModelConfig.
func chartValues(o *Options, region string) string {
	return fmt.Sprintf(`providers:
  default: bedrock
  bedrock:
    provider: Bedrock
    model: %s
    apiKeySecretRef: %s
    config:
      region: %s
`, o.BedrockModel, keySecret, region)
}

func cliConfig(valuesFile string) string {
	return fmt.Sprintf("install:\n  kagent:\n    valuesFiles:\n    - %s\n", valuesFile)
}

func (i *cliInstaller) Install(options application.Options) error {
	o, ok := options.(*Options)
	if !ok {
		return fmt.Errorf("internal error: unexpected options type %T", options)
	}
	region := aws.Region()

	if o.KeyHours < 1 || o.KeyHours > 12 {
		return fmt.Errorf("--key-hours must be from 1 to 12")
	}
	if err := checkNodes(application.IsAutoMode(o.Cluster), o.ClusterName); err != nil {
		return err
	}

	if i.dryRun {
		fmt.Println("\nkagent CLI Installer Dry Run:")
		fmt.Printf("1. Check that the kagent CLI and Helm 3 are on the PATH, that kubectl points to the cluster and that "+
			"the cluster has a default StorageClass\n"+
			"2. Create the namespace %q and the Secret %q with a short-term Amazon Bedrock API key (%d hours at most)\n"+
			"3. Run: kagent install --provider Bedrock --namespace %s --config <file> with these Helm values for the kagent chart:\n\n%s",
			o.Namespace, keySecret, o.KeyHours, o.Namespace, chartValues(o, region))
		return nil
	}

	if err := checkTools(); err != nil {
		return err
	}
	if err := checkContext(o.KubeContext()); err != nil {
		return err
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if err := checkStorageClass(client, o.ClusterName); err != nil {
		return err
	}

	key, err := bedrockAPIKey(context.Background(), aws.GetConfig(), region, time.Duration(o.KeyHours)*time.Hour, time.Now())
	if err != nil {
		return err
	}
	if err := applyKeySecret(client, o.Namespace, key); err != nil {
		return err
	}
	fmt.Printf("Wrote Secret %q in namespace %q with a Bedrock API key that works for %s at most\n", keySecret, o.Namespace, hours(o.KeyHours))

	dir, err := os.MkdirTemp("", "eksdemo-kagent-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	valuesFile, configFile := filepath.Join(dir, "values.yaml"), filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(valuesFile, []byte(chartValues(o, region)), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(configFile, []byte(cliConfig(valuesFile)), 0o600); err != nil {
		return err
	}

	// "--provider Bedrock" alone fails in kagent 1.1.0, because its chart has no Bedrock entry: the values file
	// above adds one. The CLI wants the key of the provider in the environment, and the agents read it from the Secret.
	if err := run([]string{keySecretName + "=" + key}, "kagent", "install", "--provider", "Bedrock", "--namespace", o.Namespace,
		"--config", configFile, "--timeout", "15m"); err != nil {
		return fmt.Errorf("kagent install failed: %w", err)
	}

	fmt.Printf("\nkagent is installed with the model %s. Open its UI with:\n"+
		"  kubectl -n %s port-forward svc/kagent-ui 8080:8080\n", o.BedrockModel, o.Namespace)

	return nil
}

func (i *cliInstaller) Uninstall(options application.Options) error {
	o := options.Common()

	if err := checkTools(); err != nil {
		return err
	}
	if err := checkContext(o.KubeContext()); err != nil {
		return err
	}

	// Without a terminal the CLI stops when it finds WorkerPools it did not create, so it is told what to do
	if err := run(nil, "kagent", "uninstall", "--namespace", o.Namespace, "--timeout", "10m", "--delete-worker-pools"); err != nil {
		return fmt.Errorf("kagent uninstall failed: %w", err)
	}

	client, err := kubernetes.Client(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	// The CLI keeps the namespace, and with it the Secret that this application created
	err = client.CoreV1().Secrets(o.Namespace).Delete(context.Background(), keySecret, metav1.DeleteOptions{})
	if err != nil && !api_errors.IsNotFound(err) {
		return fmt.Errorf("failed to delete Secret %q in namespace %q: %w", keySecret, o.Namespace, err)
	}

	return nil
}

// run executes a program with the output on the terminal, and with extra environment variables for it only.
func run(env []string, name string, args ...string) error {
	command := exec.Command(name, args...)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.Env = append(os.Environ(), env...)
	return command.Run()
}

var helmMajorRe = regexp.MustCompile(`v(\d+)\.\d+\.\d+`)

// checkTools looks for the two programs the install runs. With Helm 4 the installer of kagent 1.1.0 stops with
// "rendered controller deployment has no service account", which does not say that Helm is the reason.
func checkTools() error {
	if _, err := exec.LookPath("kagent"); err != nil {
		return fmt.Errorf("the kagent CLI is not on the PATH. Get it from https://github.com/kagent-dev/kagent/releases " +
			"(1.1.0 or later), or with: brew install kagent")
	}

	out, err := exec.Command("helm", "version", "--short").Output()
	if err != nil {
		return fmt.Errorf("helm is not on the PATH, and the kagent CLI installs with it. Install Helm 3.17 or a later 3.x")
	}
	if err := helmSupported(string(out)); err != nil {
		return err
	}

	return nil
}

func helmSupported(version string) error {
	m := helmMajorRe.FindStringSubmatch(version)
	if m == nil {
		return fmt.Errorf("could not read the Helm version from %q", strings.TrimSpace(version))
	}
	if m[1] != "3" {
		return fmt.Errorf("the helm on the PATH is %s, and the installer of kagent needs Helm 3 (3.17 or later). "+
			"Put a Helm 3 first on the PATH for this command", strings.TrimSpace(version))
	}
	return nil
}

// checkContext stops when kubectl does not point to the cluster of "-c": the kagent CLI has no flag for the
// context and installs wherever kubectl points.
func checkContext(want string) error {
	raw, err := kubernetes.Kubeconfig()
	if err != nil {
		return fmt.Errorf("failed to read the kubeconfig: %w", err)
	}
	if raw.CurrentContext != want {
		return fmt.Errorf("kubectl points to the context %q, and the kagent CLI installs there. Point it to the "+
			"cluster first: kubectl config use-context %s", raw.CurrentContext, want)
	}
	return nil
}

const defaultClassAnnotation = "storageclass.kubernetes.io/is-default-class"

// checkStorageClass stops when no StorageClass is the default one: the PostgreSQL of kagent would stay Pending,
// and the install would end with a timeout that does not say why.
func hours(n int) string {
	if n == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", n)
}

// checkNodes stops on EKS Auto Mode. kagent 1.1.0 runs each agent in a gVisor sandbox, and on the Bottlerocket nodes
// of Auto Mode that sandbox does not start ("runsc create: exit status 128"). The install itself ends without an
// error and the agents never get ready, so it is better to say it before the three minutes of install.
// Measured on Kubernetes 1.37 on 2026-12-23.
func checkNodes(autoMode bool, cluster string) error {
	if !autoMode {
		return nil
	}
	return fmt.Errorf("cluster %q runs EKS Auto Mode, and the agents of kagent 1.1.0 do not start on its nodes: "+
		"each agent runs in a gVisor sandbox, which fails to start there (runsc create: exit status 128). "+
		"Install kagent on a cluster with node groups, for example: eksdemo create cluster <name>", cluster)
}

func checkStorageClass(client k8s.Interface, cluster string) error {
	classes, err := client.StorageV1().StorageClasses().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to list the StorageClasses: %w", err)
	}
	for _, class := range classes.Items {
		if class.Annotations[defaultClassAnnotation] == "true" {
			return nil
		}
	}
	return fmt.Errorf("the cluster has no default StorageClass, and the database of kagent needs a volume. "+
		"Install one with: eksdemo install storage-ebs-csi -c %s", cluster)
}

func applyKeySecret(client k8s.Interface, namespace, key string) error {
	ctx := context.Background()

	_, err := client.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, metav1.CreateOptions{})
	if err != nil && !api_errors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create namespace %q: %w", namespace, err)
	}

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: keySecret, Namespace: namespace},
		StringData: map[string]string{keySecretName: key},
	}
	_, err = client.CoreV1().Secrets(namespace).Create(ctx, secret, metav1.CreateOptions{})
	if api_errors.IsAlreadyExists(err) {
		// A second install renews the key
		_, err = client.CoreV1().Secrets(namespace).Update(ctx, secret, metav1.UpdateOptions{})
	}
	if err != nil {
		return fmt.Errorf("failed to write Secret %q in namespace %q: %w", keySecret, namespace, err)
	}

	return nil
}

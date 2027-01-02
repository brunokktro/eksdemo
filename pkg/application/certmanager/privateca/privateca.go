// Package privateca is the issuer of cert-manager for AWS Private CA: certificates of a private certificate
// authority of the account, for example for mutual TLS between workloads.
package privateca

import (
	"context"
	"fmt"
	"regexp"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/cloudformation"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/installer"
	"github.com/brunokktro/eksdemo/pkg/kubernetes"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/resource/irsa"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Docs:    https://cert-manager.github.io/aws-privateca-issuer/
// GitHub:  https://github.com/cert-manager/aws-privateca-issuer
// Helm:    https://github.com/cert-manager/aws-privateca-issuer/tree/main/charts/aws-pca-issuer
// Repo:    https://gallery.ecr.aws/k1n1h4h4/cert-manager-aws-privateca-issuer
// Version: Latest Chart is v1.14.0, App v1.14.0 (as of 01/02/27). v1.14.1 is released with no chart yet.

const (
	// IssuerName is the AWSPCAClusterIssuer that the install creates.
	IssuerName = "aws-privateca"

	// The stack of --create-ca is eksdemo-<cluster>-<this>, and its output with the ARN of the authority.
	caStackName = "private-ca"
	caOutput    = "CertificateAuthorityArn"

	// ClusterTag is on the certificate authority of --create-ca. The IAM role of the issuer may use only an
	// authority with it.
	ClusterTag = "eksdemo.io/cluster"
)

var caARN = regexp.MustCompile(`^arn:aws[a-z-]*:acm-pca:[a-z0-9-]+:\d{12}:certificate-authority/[0-9a-f-]{36}$`)

type Options struct {
	application.ApplicationOptions

	// CAArn is the certificate authority that the issuer signs with.
	CAArn string
	// CreateCA creates one for the demo, in the place of --ca-arn.
	CreateCA bool

	role *irsa.IrsaOptions
}

func NewApp() *application.Application {
	options := &Options{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "v1.14.0",
				Latest:        "v1.14.0",
				PreviousChart: "v1.13.0",
				Previous:      "v1.13.0",
			},
			Namespace:      "aws-privateca-issuer",
			ServiceAccount: "aws-privateca-issuer",
		},
		role: &irsa.IrsaOptions{
			CommonOptions: resource.CommonOptions{Name: "aws-privateca-issuer-irsa"},
			PolicyType:    irsa.PolicyDocument,
			// Written when the flags are known. An uninstall has no flags, and renders this one.
			PolicyDocTemplate: &template.TextTemplate{Template: policyOfTaggedAuthorities},
		},
	}

	ca := &resource.Resource{
		Options: &resource.CommonOptions{Name: caStackName},
		Manager: &onlyWithCreateCA{
			Manager: &cloudformation.ResourceManager{
				Capabilities: []cftypes.Capability{},
				Template:     &template.TextTemplate{Template: caTemplate},
			},
			options: options,
		},
	}

	return &application.Application{
		Command: cmd.Command{
			Name:        "aws-privateca-issuer",
			Description: "cert-manager issuer for AWS Private CA: certificates of a private authority, for mutual TLS",
			Aliases:     []string{"privateca-issuer", "pca-issuer", "aws-pca-issuer"},
		},

		Dependencies: []*resource.Resource{
			ca,
			irsa.NewResourceWithOptions(options.role),
		},

		Flags: cmd.Flags{
			&cmd.StringFlag{
				CommandFlag: cmd.CommandFlag{
					Name:        "ca-arn",
					Description: "ARN of the certificate authority of AWS Private CA that signs the certificates",
					Validate: func(_ *cobra.Command, _ []string) error {
						return options.validate()
					},
				},
				Option: &options.CAArn,
			},
			&cmd.BoolFlag{
				CommandFlag: cmd.CommandFlag{
					Name: "create-ca",
					Description: "create a root certificate authority for the demo, in short-lived certificate mode: " +
						"certificates of 7 days at most, about 50 USD a month while it exists",
				},
				Option: &options.CreateCA,
			},
		},

		Installer: &installer.WithCleanup{
			Installer: &installer.HelmInstaller{
				ChartName:     "aws-privateca-issuer",
				ReleaseName:   "aws-privateca-issuer",
				RepositoryURL: "https://cert-manager.github.io/aws-privateca-issuer",
				ValuesTemplate: &template.TextTemplate{
					Template: valuesTemplate,
				},
				ExtraResources: &template.TextTemplate{
					Template: issuerTemplate,
				},
				// A Certificate comes right after, and the issuer has to be running to sign it.
				Wait: true,
			},
			After: deleteDefinitions,
		},

		Options: options,
	}
}

func (o *Options) validate() error {
	switch {
	case o.CAArn == "" && !o.CreateCA:
		return fmt.Errorf("the issuer needs a certificate authority: --ca-arn <arn> for one that exists, or --create-ca for a " +
			"new one for the demo")
	case o.CAArn != "" && o.CreateCA:
		return fmt.Errorf("--ca-arn and --create-ca do not go together: the issuer signs with one certificate authority")
	case o.CAArn != "" && !caARN.MatchString(o.CAArn):
		return fmt.Errorf("--ca-arn is the ARN of a certificate authority of AWS Private CA, "+
			"arn:aws:acm-pca:<region>:<account>:certificate-authority/<id>: got %q", o.CAArn)
	}

	return nil
}

// IssuerName is the name of the AWSPCAClusterIssuer.
func (o *Options) IssuerName() string { return IssuerName }

// ClusterTag is the tag of the certificate authority of --create-ca.
func (o *Options) ClusterTag() string { return ClusterTag }

// PreDependencies writes the policy of the role, which depends on the flags.
func (o *Options) PreDependencies(action application.Action) error {
	if err := o.ApplicationOptions.PreDependencies(action); err != nil {
		return err
	}
	if action != application.Install {
		return nil
	}

	if o.CAArn != "" {
		o.role.PolicyDocTemplate = &template.TextTemplate{Template: policyOfOneAuthority(o.CAArn)}
	}

	// Before the stack and the role: an install that stops here has created nothing.
	if o.DryRun {
		return nil
	}
	dynamicClient, err := kubernetes.DynamicClient(o.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}
	if _, err := dynamicClient.Resource(crdGVR).Get(context.Background(), "certificates.cert-manager.io", metav1.GetOptions{}); err != nil {
		return fmt.Errorf("cert-manager is not installed, and this is an issuer of it. "+
			"Install it with: eksdemo install cert-manager -c %s", o.ClusterName)
	}

	return nil
}

var crdGVR = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

// PreInstall reads, with --create-ca, the ARN of the authority that the stack created.
func (o *Options) PreInstall() error {
	if o.DryRun {
		if o.CreateCA {
			o.CAArn = "<the certificate authority of the stack>"
		}
		return nil
	}

	if !o.CreateCA {
		return nil
	}

	stackName := fmt.Sprintf("eksdemo-%s-%s", o.ClusterName, caStackName)
	stacks, err := aws.NewCloudformationClient().DescribeStacks(stackName)
	if err != nil {
		return fmt.Errorf("reading the stack %q failed: %w", stackName, err)
	}
	for _, stack := range stacks {
		for _, output := range stack.Outputs {
			if awssdk.ToString(output.OutputKey) == caOutput {
				o.CAArn = awssdk.ToString(output.OutputValue)
			}
		}
	}
	if o.CAArn == "" {
		return fmt.Errorf("the stack %q has no output %q", stackName, caOutput)
	}

	return nil
}

// onlyWithCreateCA creates the stack of the certificate authority only with --create-ca. It is always deleted:
// an uninstall has no flags, and the delete of a stack that is not there does nothing.
type onlyWithCreateCA struct {
	resource.Manager
	options *Options
}

func (m *onlyWithCreateCA) Create(options resource.Options) error {
	if !m.options.CreateCA {
		fmt.Println("Not needed: no --create-ca")
		return nil
	}

	return m.Manager.Create(options)
}

func (m *onlyWithCreateCA) Update(options resource.Options, cmd *cobra.Command) error {
	return m.Manager.Update(options, cmd)
}

// The chart has its two definitions in the folder that Helm installs from and never deletes from. Deleting
// them deletes every issuer of AWS Private CA in the cluster, which an uninstall of the issuer means anyway.
func deleteDefinitions(options application.Options) error {
	dynamicClient, err := kubernetes.DynamicClient(options.KubeContext())
	if err != nil {
		return fmt.Errorf("failed creating kubernetes client: %w", err)
	}

	for _, name := range []string{"awspcaclusterissuers.awspca.cert-manager.io", "awspcaissuers.awspca.cert-manager.io"} {
		err := dynamicClient.Resource(crdGVR).Delete(context.Background(), name, metav1.DeleteOptions{})
		if err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("failed to delete the definition %q: %w", name, err)
		}
	}

	return nil
}

// What the issuer calls, as its project documents, on one certificate authority.
// https://cert-manager.github.io/aws-privateca-issuer/#configuration
func policyOfOneAuthority(arn string) string {
	return fmt.Sprintf(`
Version: '2012-10-17'
Statement:
- Sid: awspcaissuer
  Effect: Allow
  Action:
  - acm-pca:DescribeCertificateAuthority
  - acm-pca:GetCertificate
  - acm-pca:IssueCertificate
  Resource: %q
`, arn)
}

// With --create-ca the ARN is not known when the role is created, so the role may use the authorities with
// the tag of the cluster, which the stack puts on the one it creates.
const policyOfTaggedAuthorities = `
Version: '2012-10-17'
Statement:
- Sid: awspcaissuer
  Effect: Allow
  Action:
  - acm-pca:DescribeCertificateAuthority
  - acm-pca:GetCertificate
  - acm-pca:IssueCertificate
  Resource: "arn:{{ .Partition }}:acm-pca:{{ .Region }}:{{ .Account }}:certificate-authority/*"
  Condition:
    StringEquals:
      aws:ResourceTag/` + ClusterTag + `: {{ .ClusterName }}
`

// https://github.com/cert-manager/aws-privateca-issuer/blob/main/charts/aws-pca-issuer/values.yaml
const valuesTemplate = `---
fullnameOverride: aws-privateca-issuer
image:
  tag: {{ .Version }}
serviceAccount:
  name: {{ .ServiceAccount }}
  annotations:
    {{ .IrsaAnnotation }}
`

// The issuer of the whole cluster: a Certificate of any namespace names it, with the group and the kind below.
const issuerTemplate = `
apiVersion: awspca.cert-manager.io/v1beta1
kind: AWSPCAClusterIssuer
metadata:
  name: {{ .IssuerName }}
spec:
  arn: {{ .CAArn }}
  region: {{ .Region }}
`

// A root certificate authority with its own certificate, active. In short-lived certificate mode it signs
// certificates of seven days at most and costs less by the month. The three resources are what the console
// does in one page: the authority, its self-signed certificate, and the activation with it.
//
// https://docs.aws.amazon.com/AWSCloudFormation/latest/TemplateReference/aws-resource-acmpca-certificateauthority.html
const caTemplate = `AWSTemplateFormatVersion: "2010-09-09"
Description: "eksdemo: a root certificate authority of AWS Private CA for cluster {{ .ClusterName }}, in short-lived certificate mode"
Resources:
  CertificateAuthority:
    Type: AWS::ACMPCA::CertificateAuthority
    Properties:
      Type: ROOT
      KeyAlgorithm: EC_prime256v1
      SigningAlgorithm: SHA256WITHECDSA
      UsageMode: SHORT_LIVED_CERTIFICATE
      Subject:
        Organization: eksdemo
        CommonName: "eksdemo {{ .ClusterName }}"
      Tags:
      - Key: ` + ClusterTag + `
        Value: {{ .ClusterName }}
  RootCertificate:
    Type: AWS::ACMPCA::Certificate
    Properties:
      CertificateAuthorityArn: !Ref CertificateAuthority
      CertificateSigningRequest: !GetAtt CertificateAuthority.CertificateSigningRequest
      SigningAlgorithm: SHA256WITHECDSA
      TemplateArn: arn:{{ .Partition }}:acm-pca:::template/RootCACertificate/V1
      Validity:
        Type: YEARS
        Value: 1
  Activation:
    Type: AWS::ACMPCA::CertificateAuthorityActivation
    Properties:
      CertificateAuthorityArn: !Ref CertificateAuthority
      Certificate: !GetAtt RootCertificate.Certificate
      Status: ACTIVE
Outputs:
  ` + caOutput + `:
    Value: !Ref CertificateAuthority
`

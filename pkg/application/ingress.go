package application

import (
	"fmt"
	"strings"

	"github.com/brunokktro/eksdemo/pkg/application/ingress"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/brunokktro/eksdemo/pkg/template"
	"github.com/spf13/cobra"
)

type IngressOptions struct {
	IngressClass       string
	IngressHost        string
	IngressOnly        bool
	Internal           bool
	NginxBasicAuthPass string
	NLB                bool
	Public             bool
	TargetType         string

	ingressTemplate template.Template
	serviceTemplate template.Template
}

func NewIngressOptions(ingressOnly bool) IngressOptions {
	return IngressOptions{
		IngressClass: "alb",
		IngressOnly:  ingressOnly,
		TargetType:   "ip",
		ingressTemplate: &template.TextTemplate{
			Template: ingressAnnotationsTemplate,
		},
		serviceTemplate: &template.TextTemplate{
			Template: strings.TrimPrefix(serviceAnnotationsTemplate, "\n"),
		},
	}
}

func (o *IngressOptions) IngressAnnotations() (string, error) {
	return o.ingressTemplate.Render(o)
}

func (o *IngressOptions) NewIngressFlags() cmd.Flags {
	var ingressHostDesc, targetTypeDesc string

	if o.IngressOnly {
		ingressHostDesc += "hostname for Ingress with TLS"
		targetTypeDesc += "target type when deploying ALB Ingress"
	} else {
		ingressHostDesc += "hostname for Ingress with TLS (default is Service of type ClusterIP)"
		targetTypeDesc += "target type when deploying NLB or ALB Ingress"
	}

	ingressFlags := cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "ingress-class",
				Description: "name of IngressClass",
				Validate: func(cmd *cobra.Command, args []string) error {
					if o.IngressClass != "alb" && o.IngressHost == "" {
						return fmt.Errorf("%q flag can only be used with %q flag", "ingress-class", "ingress-host")
					}
					return nil
				},
			},
			Option: &o.IngressClass,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "ingress-host",
				Description: ingressHostDesc,
				Shorthand:   "I",
				Required:    o.IngressOnly,
			},
			Option: &o.IngressHost,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "nginx-pass",
				Description: "basic auth password for admin user (only valid with --ingress-class=nginx)",
				Shorthand:   "X",
				Validate: func(cmd *cobra.Command, args []string) error {
					if o.NginxBasicAuthPass != "" && o.IngressClass != "nginx" {
						return fmt.Errorf("%q flag can only be used with %q)", "nginx-pass", "--ingress-class=nginx")
					}
					return nil
				},
			},
			Option: &o.NginxBasicAuthPass,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "target-type",
				Description: targetTypeDesc,
				Validate: func(cmd *cobra.Command, args []string) error {
					if o.TargetType == "instance" && !o.NLB && o.IngressHost == "" {
						return fmt.Errorf("%q flag can only be used with %q or %q flags", "target-type", "nlb", "ingress-host")
					}

					return nil
				},
			},
			Choices: []string{"instance", "ip"},
			Option:  &o.TargetType,
		},
	}

	schemeDesc := "use an internal load balancer: reached from the VPC and the networks connected to it, not from the internet"
	if !o.IngressOnly {
		schemeDesc += " (alone, a Service of type LoadBalancer)"
	}
	ingressFlags = append(ingressFlags, &cmd.BoolFlag{
		CommandFlag: cmd.CommandFlag{
			Name:        "internal",
			Description: schemeDesc,
			Validate: func(_ *cobra.Command, _ []string) error {
				return o.validateInternal()
			},
		},
		Option: &o.Internal,
	})

	if !o.IngressOnly {
		serviceFlag := &cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "nlb",
				Description: "expose with an NLB (when not using Ingress): internet-facing, or an internal NLB with --internal",
				Validate: func(cmd *cobra.Command, args []string) error {
					if o.NLB && o.IngressHost != "" {
						return fmt.Errorf("%q flag cannot be used with %q flag", "nlb", "ingress-host")
					}
					return nil
				},
			},
			Option: &o.NLB,
		}

		publicFlag := &cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "public",
				Description: "expose with an internet-facing Service of type LoadBalancer (default is ClusterIP, reach it with kubectl port-forward)",
				Validate: func(cmd *cobra.Command, args []string) error {
					if o.Public && o.IngressHost != "" {
						return fmt.Errorf("%q flag cannot be used with %q flag", "public", "ingress-host")
					}
					return nil
				},
			},
			Option: &o.Public,
		}

		ingressFlags = append(ingressFlags, serviceFlag, publicFlag)
	}

	return ingressFlags
}

func (o *IngressOptions) PostInstallResources(name string) []*resource.Resource {
	if len(o.NginxBasicAuthPass) > 0 {
		return []*resource.Resource{ingress.BasicAuthSecret(name, o.NginxBasicAuthPass)}
	}
	return nil
}

func (o *IngressOptions) ServiceAnnotations() (string, error) {
	if o.ServiceType() == "ClusterIP" {
		return "{}", nil
	}

	return o.serviceTemplate.Render(o)
}

// ServiceType is ClusterIP unless the user asks for a load balancer with the "public", "nlb" or "internal"
// flag. An Ingress, requested with "ingress-host", always fronts a ClusterIP Service.
func (o *IngressOptions) ServiceType() string {
	if o.IngressHost == "" && (o.Public || o.NLB || o.Internal) {
		return `LoadBalancer`
	}

	return `ClusterIP`
}

// Scheme is the scheme of the load balancer that the application creates, for its Ingress or for its Service.
func (o *IngressOptions) Scheme() string {
	if o.Internal {
		return "internal"
	}

	return "internet-facing"
}

// validateInternal refuses the flags that "internal" does not go with.
func (o *IngressOptions) validateInternal() error {
	if !o.Internal {
		return nil
	}
	if o.Public {
		return fmt.Errorf("%q and %q do not go together: %q alone creates a Service of type LoadBalancer with an internal load balancer, "+
			"and with %q an internal NLB", "--internal", "--public", "--internal", "--nlb")
	}
	if o.IngressHost != "" && o.IngressClass != "alb" {
		return fmt.Errorf("%q works on the load balancer that the application creates, and with --ingress-class=%s "+
			"the load balancer is the one of the ingress controller: its scheme is set where that controller is installed",
			"--internal", o.IngressClass)
	}

	return nil
}

const ingressAnnotationsTemplate = `
{{- if eq .IngressClass "alb" -}}
alb.ingress.kubernetes.io/listen-ports: '[{"HTTP": 80}, {"HTTPS":443}]'
alb.ingress.kubernetes.io/scheme: {{ .Scheme }}
alb.ingress.kubernetes.io/ssl-redirect: '443'
alb.ingress.kubernetes.io/target-type: {{ .TargetType }}
{{- else -}}
cert-manager.io/cluster-issuer: letsencrypt-prod
{{- end -}}
{{- if .NginxBasicAuthPass }}
nginx.ingress.kubernetes.io/auth-type: basic
nginx.ingress.kubernetes.io/auth-secret: basic-auth
nginx.ingress.kubernetes.io/auth-realm: "Authentication Required"
{{- end -}}
`

const serviceAnnotationsTemplate = `
service.beta.kubernetes.io/aws-load-balancer-cross-zone-load-balancing-enabled: "true"
service.beta.kubernetes.io/aws-load-balancer-scheme: {{ .Scheme }}
{{- if .Internal }}
service.beta.kubernetes.io/aws-load-balancer-internal: "true"
{{- end }}
{{- if .NLB }}
service.beta.kubernetes.io/aws-load-balancer-nlb-target-type: {{ .TargetType }}
service.beta.kubernetes.io/aws-load-balancer-type: external
{{- end -}}
`

package vscode

import (
	"fmt"
	"regexp"
	"time"

	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
	"github.com/spf13/cobra"
)

// CloudFormation stack names allow letters, digits and hyphens. The prefix uses 15 of the 128 characters.
var validName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,62}$`)

type Options struct {
	resource.CommonOptions

	EksdemoRef   string
	IdleTimeout  time.Duration
	InstanceType string
	PolicyARN    string
	SubnetID     string
	VolumeSize   int
}

func newOptions() (o *Options, createFlags cmd.Flags) {
	o = &Options{
		CommonOptions: resource.CommonOptions{
			ClusterFlagOptional: true,
		},
		EksdemoRef:   "main",
		IdleTimeout:  2 * time.Hour,
		InstanceType: "t3.large",
		VolumeSize:   40,
	}

	createFlags = cmd.Flags{
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "instance-type",
				Description: "x86_64 instance type with at least 8 GiB of memory",
				Shorthand:   "i",
			},
			Option: &o.InstanceType,
		},
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "volume-size",
				Description: "root volume size in GiB",
				Validate: func(_ *cobra.Command, _ []string) error {
					if o.VolumeSize < 20 {
						return fmt.Errorf("%q must be at least 20", "volume-size")
					}
					return nil
				},
			},
			Option: &o.VolumeSize,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "subnet-id",
				Description: "subnet with outbound internet access " +
					"(defaults to a public subnet of the cluster VPC, or of the default VPC without --cluster)",
			},
			Option: &o.SubnetID,
		},
		&cmd.DurationFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "idle-timeout",
				Description: "stop the instance after this long without a browser connected (0 to disable)",
				Validate: func(_ *cobra.Command, _ []string) error {
					if o.IdleTimeout < 0 || (o.IdleTimeout > 0 && o.IdleTimeout < 10*time.Minute) {
						return fmt.Errorf("%q must be 0 or at least 10m", "idle-timeout")
					}
					return nil
				},
			},
			Option: &o.IdleTimeout,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "policy-arn",
				Description: "managed policy for the instance role, needed to run eksdemo or the AWS CLI inside the IDE " +
					"(default is Systems Manager access only)",
			},
			Option: &o.PolicyARN,
		},
		&cmd.StringFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "eksdemo-ref",
				Description: "branch or tag of eksdemo to build inside the IDE",
			},
			Option: &o.EksdemoRef,
		},
	}

	return
}

func (o *Options) Validate(args []string) error {
	if len(args) > 0 && !validName.MatchString(args[0]) {
		return fmt.Errorf("%q is not a valid name: use letters, digits and hyphens, starting with a letter", args[0])
	}

	// The IDE gets access to the cluster through an EKS access entry, which CONFIG_MAP-only clusters reject.
	if c := o.Cluster; c != nil && c.AccessConfig != nil && c.AccessConfig.AuthenticationMode == ekstypes.AuthenticationModeConfigMap {
		return fmt.Errorf("cluster %q uses authentication mode CONFIG_MAP, which does not support access entries; "+
			"run: aws eks update-cluster-config --name %s --access-config authenticationMode=API_AND_CONFIG_MAP",
			o.ClusterName, o.ClusterName)
	}

	return nil
}

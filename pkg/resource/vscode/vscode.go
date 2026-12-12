// Package vscode creates a browser VS Code IDE (code-server) on an EC2 instance. The instance has
// no inbound rule and is reached through an AWS Systems Manager port forwarding session.
package vscode

import (
	_ "embed"

	"github.com/brunokktro/eksdemo/pkg/cmd"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

// Template is the CloudFormation template of the IDE. It is a plain template with no eksdemo
// placeholders, so it can also be deployed directly with the AWS CLI or the console.
//
//go:embed vscode-server.yaml
var Template string

func NewResource() *resource.Resource {
	options, createFlags := newOptions()

	return &resource.Resource{
		Command: cmd.Command{
			Name:        "vscode",
			Description: "VS Code IDE in the browser with the Kubernetes tools preinstalled",
			Aliases:     []string{"ide"},
			CreateArgs:  []string{"NAME"},
			Args:        []string{"NAME"},
		},

		CreateFlags: createFlags,

		Manager: &Manager{},

		Options: options,
	}
}

package application

import (
	"os"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/helm"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Getter struct {
	resource.EmptyInit
}

func NewGetter(ec2Client *aws.EC2Client) *Getter {
	return &Getter{}
}

func (g *Getter) Get(id string, output printer.Output, options resource.Options) error {
	releases, err := helm.List(options.Common().KubeContext)
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, NewPrinter(releases))
}

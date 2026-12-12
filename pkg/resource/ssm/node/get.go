package node

import (
	"os"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Getter struct {
	resource.EmptyInit
}

func (g *Getter) Get(instanceId string, output printer.Output, options resource.Options) error {
	nodes, err := aws.NewSSMClient().DescribeInstanceInformation(instanceId)
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, NewPrinter(nodes))
}

package event_rule

import (
	"os"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Getter struct {
	eventBridgeClient *aws.EventBridgeClient
}

func NewGetter(eventBridgeClient *aws.EventBridgeClient) *Getter {
	return &Getter{eventBridgeClient}
}

func (g *Getter) Init() {
	if g.eventBridgeClient == nil {
		g.eventBridgeClient = aws.NewEventBridgeClient()
	}
}

func (g *Getter) Get(namePrefix string, output printer.Output, options resource.Options) error {
	rules, err := g.eventBridgeClient.ListRules(namePrefix)
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, NewPrinter(rules))
}

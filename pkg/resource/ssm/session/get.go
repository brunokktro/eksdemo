package session

import (
	"fmt"
	"os"

	"github.com/brunokktro/eksdemo/pkg/aws"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

type Getter struct {
	resource.EmptyInit
}

func (g *Getter) Get(id string, output printer.Output, options resource.Options) error {
	sessOptions, ok := options.(*SessionOptions)
	if !ok {
		return fmt.Errorf("internal error, unable to cast options to SessionOptions")
	}

	state := "Active"
	if sessOptions.History {
		state = "History"
	}

	sessions, err := aws.NewSSMClient().DescribeSessions(id, state)
	if err != nil {
		return err
	}

	return output.Print(os.Stdout, NewPrinter(sessions))
}

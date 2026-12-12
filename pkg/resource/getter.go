package resource

import "github.com/brunokktro/eksdemo/pkg/printer"

type Getter interface {
	Get(string, printer.Output, Options) error
	Init()
}

type EmptyInit struct{}

func (i *EmptyInit) Init() {}

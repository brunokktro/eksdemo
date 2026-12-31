package fis_experiment

import (
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/fis/types"
	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/hako/durafmt"
)

type Printer struct {
	experiments []types.ExperimentSummary
}

func NewPrinter(experiments []types.ExperimentSummary) *Printer {
	return &Printer{experiments}
}

func (p *Printer) PrintTable(writer io.Writer) error {
	table := printer.NewTablePrinter()
	table.SetHeader([]string{"Age", "State", "Id", "Experiment"})

	for _, e := range p.experiments {
		age := durafmt.ParseShort(time.Since(aws.ToTime(e.CreationTime)))

		state := ""
		if e.State != nil {
			state = string(e.State.Status)
		}

		table.AppendRow([]string{
			age.String(),
			state,
			aws.ToString(e.Id),
			e.Tags[ExperimentTag],
		})
	}

	table.Print(writer)

	return nil
}

func (p *Printer) PrintJSON(writer io.Writer) error {
	return printer.EncodeJSON(writer, p.experiments)
}

func (p *Printer) PrintYAML(writer io.Writer) error {
	return printer.EncodeYAML(writer, p.experiments)
}

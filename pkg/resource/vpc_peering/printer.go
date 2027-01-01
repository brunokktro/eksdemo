package vpc_peering

import (
	"io"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/printer"
)

type Printer struct {
	connections []types.VpcPeeringConnection
}

func NewPrinter(connections []types.VpcPeeringConnection) *Printer {
	return &Printer{connections}
}

func (p *Printer) PrintTable(writer io.Writer) error {
	table := printer.NewTablePrinter()
	table.SetHeader([]string{"Status", "Id", "Cluster", "VPC", "Peer Cluster", "Peer VPC"})

	for _, c := range p.connections {
		status := ""
		if c.Status != nil {
			status = string(c.Status.Code)
		}

		requester, accepter := "", ""
		if c.RequesterVpcInfo != nil {
			requester = awssdk.ToString(c.RequesterVpcInfo.VpcId) + " " + awssdk.ToString(c.RequesterVpcInfo.CidrBlock)
		}
		if c.AccepterVpcInfo != nil {
			accepter = awssdk.ToString(c.AccepterVpcInfo.VpcId) + " " + awssdk.ToString(c.AccepterVpcInfo.CidrBlock)
		}

		table.AppendRow([]string{
			status,
			awssdk.ToString(c.VpcPeeringConnectionId),
			tag(c, ClusterTag),
			requester,
			tag(c, PeerTag),
			accepter,
		})
	}

	table.Print(writer)

	return nil
}

func (p *Printer) PrintJSON(writer io.Writer) error {
	return printer.EncodeJSON(writer, p.connections)
}

func (p *Printer) PrintYAML(writer io.Writer) error {
	return printer.EncodeYAML(writer, p.connections)
}

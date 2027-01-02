package subnet

import (
	"io"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/brunokktro/eksdemo/pkg/printer"
)

type SubnetPrinter struct {
	subnets       []types.Subnet
	multipleCidrs bool

	// With --show-prefix-count: the /28 blocks of each subnet, by subnet id.
	prefixes map[string]PrefixCount
}

// WithPrefixes is an item of the JSON and YAML output with --show-prefix-count.
type WithPrefixes struct {
	Subnet           types.Subnet
	FreePrefixes     int
	AssignedPrefixes int
}

func NewPrinter(subnets []types.Subnet) *SubnetPrinter {
	return &SubnetPrinter{subnets: subnets}
}

func NewPrefixPrinter(subnets []types.Subnet, prefixes map[string]PrefixCount) *SubnetPrinter {
	return &SubnetPrinter{subnets: subnets, prefixes: prefixes}
}

func (p *SubnetPrinter) withPrefixes() []WithPrefixes {
	out := make([]WithPrefixes, 0, len(p.subnets))
	for _, subnet := range p.subnets {
		count := p.prefixes[aws.ToString(subnet.SubnetId)]
		out = append(out, WithPrefixes{Subnet: subnet, FreePrefixes: count.Free, AssignedPrefixes: count.Assigned})
	}
	return out
}

func (p *SubnetPrinter) PrintTable(writer io.Writer) error {
	table := printer.NewTablePrinter()
	header := []string{"Id", "Zone", "IPv4 CIDR", "Free", "IPv6 CIDR"}
	if p.prefixes != nil {
		header = []string{"Id", "Zone", "IPv4 CIDR", "Free", "Free /28", "Assigned /28", "IPv6 CIDR"}
	}
	table.SetHeader(header)

	for _, subnet := range p.subnets {
		v6Cidrs := make([]string, 0, len(subnet.Ipv6CidrBlockAssociationSet))
		for _, cbas := range subnet.Ipv6CidrBlockAssociationSet {
			v6Cidrs = append(v6Cidrs, aws.ToString(cbas.Ipv6CidrBlock))
		}

		if len(v6Cidrs) == 0 {
			v6Cidrs = []string{"-"}
		} else {
			p.multipleCidrs = true
		}

		row := []string{
			aws.ToString(subnet.SubnetId),
			aws.ToString(subnet.AvailabilityZone),
			aws.ToString(subnet.CidrBlock),
			strconv.Itoa(int(aws.ToInt32(subnet.AvailableIpAddressCount))),
		}
		if p.prefixes != nil {
			count := p.prefixes[aws.ToString(subnet.SubnetId)]
			row = append(row, strconv.Itoa(count.Free), strconv.Itoa(count.Assigned))
		}
		table.AppendRow(append(row, strings.Join(v6Cidrs, "\n")))
	}

	if p.multipleCidrs {
		table.SeparateRows()
	}

	table.Print(writer)

	return nil
}

func (p *SubnetPrinter) PrintJSON(writer io.Writer) error {
	if p.prefixes != nil {
		return printer.EncodeJSON(writer, p.withPrefixes())
	}
	return printer.EncodeJSON(writer, p.subnets)
}

func (p *SubnetPrinter) PrintYAML(writer io.Writer) error {
	if p.prefixes != nil {
		return printer.EncodeYAML(writer, p.withPrefixes())
	}
	return printer.EncodeYAML(writer, p.subnets)
}

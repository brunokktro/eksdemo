package node

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/brunokktro/eksdemo/pkg/printer"
	"github.com/hako/durafmt"
	v1 "k8s.io/api/core/v1"
)

type NodePrinter struct {
	nodes []v1.Node
}

func NewPrinter(nodes []v1.Node) *NodePrinter {
	return &NodePrinter{nodes}
}

func (p *NodePrinter) PrintTable(writer io.Writer) error {
	table := printer.NewTablePrinter()
	table.SetHeader([]string{"Age", "Name", "Instance Id", "Type", "Zone", "Nodegroup"})

	for _, node := range p.nodes {
		age := durafmt.ParseShort(time.Since(node.CreationTimestamp.Time))
		name, _ := shortName(node.Name)

		instanceId := node.Spec.ProviderID[strings.LastIndex(node.Spec.ProviderID, "/")+1:]
		if !strings.HasPrefix(instanceId, "i-") {
			instanceId = "-"
		}

		labels := node.GetLabels()

		instanceType, ok := labels["node.kubernetes.io/instance-type"]
		if !ok {
			instanceType, ok = labels["eks.amazonaws.com/compute-type"]
			if !ok {
				instanceType = "unknown"
			}
		}

		nodegroup, ok := labels["eks.amazonaws.com/nodegroup"]
		if !ok {
			nodegroup = "-"
		}

		zone, ok := labels["topology.kubernetes.io/zone"]
		if !ok {
			zone = "unknown"
		}

		table.AppendRow([]string{
			age.String(),
			name,
			instanceId,
			instanceType,
			zone,
			nodegroup,
		})
	}

	table.Print(writer)
	for _, node := range p.nodes {
		if _, suffix := shortName(node.Name); suffix != "" {
			fmt.Printf("* Names end with %q\n", suffix)
			break
		}
	}

	return nil
}

func (p *NodePrinter) PrintJSON(writer io.Writer) error {
	return printer.EncodeJSON(writer, p.nodes)
}

func (p *NodePrinter) PrintYAML(writer io.Writer) error {
	return printer.EncodeYAML(writer, p.nodes)
}

// shortName cuts the domain of a node name and marks the cut with ".*". The nodes of EKS Auto Mode and the hybrid
// nodes have a name with no domain ("i-0123456789abcdef0", "mi-0123456789abcdef0"): they are printed as they are.
func shortName(name string) (short, suffix string) {
	host, domain, found := strings.Cut(name, ".")
	if !found {
		return name, ""
	}
	return host + ".*", domain
}

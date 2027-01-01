package kubecost

import (
	"os"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// The CloudFormation template that the tutorial has a person deploy in the account of the report is a file that
// no Go code reads, so nothing else says when it stops being YAML. It did once: a description with a colon and
// a space in it, published, which CloudFormation refused as "YAML not well-formed".
func TestTheTemplateOfTheReportAccountIsYAML(t *testing.T) {
	const path = "../../../examples/kubecost/cur-athena-access.yaml"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var template struct {
		Description string
		Parameters  map[string]any
		Resources   map[string]struct{ Type string }
		Outputs     map[string]struct{ Description string }
	}
	if err := yaml.Unmarshal(data, &template); err != nil {
		t.Fatalf("%s is not YAML, so CloudFormation refuses it: %v", path, err)
	}

	types := []string{}
	for name, r := range template.Resources {
		types = append(types, name+"="+r.Type)
	}
	for _, want := range []string{"Database=AWS::Glue::Database", "Crawler=AWS::Glue::Crawler", "AthenaResults=AWS::S3::Bucket",
		"AccessRole=AWS::IAM::Role", "CrawlerRole=AWS::IAM::Role"} {
		if !strings.Contains(strings.Join(types, " "), want) {
			t.Errorf("the template has no %s: %v", want, types)
		}
	}
	if len(template.Parameters) != 6 || len(template.Outputs) != 3 {
		t.Errorf("%d parameters and %d outputs, want 6 and 3", len(template.Parameters), len(template.Outputs))
	}
	// CloudFormation takes a description of at most 1024 bytes.
	if n := len(template.Description); n == 0 || n > 1024 {
		t.Errorf("the description has %d bytes", n)
	}

	// The control: the line that was published does not parse.
	broken := strings.Replace(string(data), "is READY again, 43 seconds later", "is READY again: 43 seconds,", 1)
	if broken == string(data) {
		t.Fatal("the control has nothing to break: the description of the output FirstRun changed")
	}
	if err := yaml.Unmarshal([]byte(broken), &template); err == nil {
		t.Error("the template with a colon and a space in a plain description parses, so this test sees nothing")
	}
}

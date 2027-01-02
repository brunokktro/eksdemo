package nitro_sandbox

import (
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

type envelope struct {
	Version         any    `json:"version"`
	AdmissionPolicy string `json:"admission_policy"`
	RuntimePolicy   string `json:"runtime_policy"`
}

func decodePolicy(t *testing.T) ([]byte, envelope) {
	t.Helper()
	zipped, err := base64.StdEncoding.DecodeString(confidentialPolicy)
	if err != nil {
		t.Fatalf("the policy is not base64: %s", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(zipped))
	if err != nil {
		t.Fatalf("the policy is not gzip: %s", err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	var e envelope
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatalf("the policy envelope is not JSON: %s", err)
	}
	return raw, e
}

// jsonString is how a text is written inside a JSON document or a Cedar policy, without the quotes around it.
func jsonString(t *testing.T, v any) string {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(buf.String())
}

func confidentialPodSpec(t *testing.T) (annotations map[string]string, image string, command, args []string, spec map[string]any) {
	t.Helper()
	o := NewApp().Options.(*Options)
	o.Confidential = true
	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(o)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range strings.Split(out, "\n---\n") {
		var pod struct {
			Metadata struct {
				Name        string            `json:"name"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Spec map[string]any `json:"spec"`
		}
		if err := yaml.Unmarshal([]byte(doc), &pod); err != nil {
			t.Fatalf("not YAML: %s\n%s", err, doc)
		}
		if pod.Metadata.Name != "confidential" {
			continue
		}
		c := pod.Spec["containers"].([]any)[0].(map[string]any)
		for _, v := range c["command"].([]any) {
			command = append(command, v.(string))
		}
		for _, v := range c["args"].([]any) {
			args = append(args, v.(string))
		}
		return pod.Metadata.Annotations, c["image"].(string), command, args, pod.Spec
	}
	t.Fatal("the manifest has no Pod named confidential")
	return
}

func TestPolicyIsTheOneOfThePod(t *testing.T) {
	_, e := decodePolicy(t)
	annotations, image, command, args, spec := confidentialPodSpec(t)

	if annotations["sandbox.amazonaws.com/policy"] != confidentialPolicy {
		t.Error("the Pod does not carry the policy")
	}
	if spec["runtimeClassName"] != "confidential-sandbox" || spec["enableServiceLinks"] != false || spec["automountServiceAccountToken"] != false {
		t.Errorf("spec: %v", spec)
	}

	// The policy lets in the command and the arguments of the Pod, to the byte. A change to what the Pod prints
	// fails here: make the policy again, as docs/nitro-sandbox.md says.
	process := jsonString(t, append(command, args...))
	pinned := strings.Trim(jsonString(t, process), `"`)
	if !strings.Contains(e.AdmissionPolicy, `context.process_args == "`+pinned+`"`) {
		t.Errorf("the policy was made for another command than the one of the Pod. The Pod runs:\n%s", process)
	}

	// The image is named by digest, and the policy has the digest of each architecture of it.
	if image != confidentialImage || !strings.Contains(image, "@sha256:") {
		t.Errorf("image = %q", image)
	}
	repository := strings.SplitN(confidentialImage, "@", 2)[0]
	if got := strings.Count(e.AdmissionPolicy, `context.image_ref == "`+repository+`@sha256:`); got < 2 {
		t.Errorf("the policy pins %d images of %s, want one for each architecture", got, repository)
	}
	if !strings.Contains(e.AdmissionPolicy, `context.hostname == "confidential"`) {
		t.Error("the policy is not for a Pod named confidential")
	}
}

func TestPolicyDeniesExec(t *testing.T) {
	_, e := decodePolicy(t)

	for _, action := range []string{`Agent::Action::"ReadLogs"`} {
		if !strings.Contains(e.RuntimePolicy, action) {
			t.Errorf("the policy does not permit %s", action)
		}
	}
	// Cedar denies what no policy permits: exec and stdin have no permit.
	for _, action := range []string{`Action::"Exec`, `Action::"WriteStdin`, `Action::"ExecProcess`} {
		if strings.Contains(e.RuntimePolicy, "action == Agent::"+action) {
			t.Errorf("the policy permits %s", action)
		}
	}
	if !strings.Contains(e.RuntimePolicy, "exec is denied") {
		t.Error("the tool did not say that exec is denied")
	}
}

// What the sandbox measures: SHA-384 of 48 zero bytes followed by the SHA-384 of the envelope.
func TestPCR17(t *testing.T) {
	raw, _ := decodePolicy(t)

	inner := sha512.Sum384(raw)
	outer := sha512.Sum384(append(make([]byte, 48), inner[:]...))
	if got := hex.EncodeToString(outer[:]); got != confidentialPCR17 {
		t.Errorf("PCR17 of the policy is %s, and the constant says %s", got, confidentialPCR17)
	}
}

func TestConfidentialIsOptIn(t *testing.T) {
	out, err := (&template.TextTemplate{Template: manifestTemplate}).Render(NewApp().Options)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "confidential") {
		t.Error("the manifest has the confidential Pod without the flag")
	}
}

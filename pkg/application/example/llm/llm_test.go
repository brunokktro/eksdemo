package llm

import (
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	cases := []struct {
		model, wantID, wantServed string
		wantErr                   bool
	}{
		{"deepseek", "deepseek-ai/DeepSeek-R1-Distill-Qwen-7B", "DeepSeek-R1-Distill-Qwen-7B", false},
		{"GLM", "zai-org/glm-4-9b-chat-hf", "glm-4-9b-chat-hf", false},
		{"kimi", "moonshotai/Kimi-VL-A3B-Instruct", "Kimi-VL-A3B-Instruct", false},
		{"Qwen/Qwen3-8B", "Qwen/Qwen3-8B", "Qwen3-8B", false},
		{"not-a-preset", "", "", true},
		{"a/b/c", "", "", true},
		{"org/name --trust-remote-code", "", "", true},
	}
	for _, c := range cases {
		o := &Options{Model: c.model, GPUs: 1}
		err := o.resolve()
		if (err != nil) != c.wantErr {
			t.Errorf("%q: error %v, want error %v", c.model, err, c.wantErr)
			continue
		}
		if err == nil && (o.ModelID != c.wantID || o.ServedModel != c.wantServed) {
			t.Errorf("%q: got %q served as %q, want %q served as %q", c.model, o.ModelID, o.ServedModel, c.wantID, c.wantServed)
		}
	}

	if err := (&Options{Model: "deepseek", GPUs: 0}).resolve(); err == nil {
		t.Error("0 GPUs was accepted")
	}
}

// Found with DeepSeek-R1-Distill-Qwen-32B on two GPUs of 48 GiB: the weights fit, the cache for its context of
// 131,072 tokens does not, and vLLM stops. The flag adds the argument after the ones of the preset, and never
// changes the list of the preset itself.
func TestMaxModelLen(t *testing.T) {
	o := &Options{Model: "deepseek", GPUs: 1, MaxModelLen: 32768}
	if err := o.resolve(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(o.ModelArgs, " "); got != "--reasoning-parser deepseek_r1 --max-model-len 32768" {
		t.Errorf("arguments: %q", got)
	}
	if got := strings.Join(presets["deepseek"].Args, " "); got != "--reasoning-parser deepseek_r1" {
		t.Errorf("the preset was changed: %q", got)
	}

	plain := &Options{Model: "glm", GPUs: 1}
	if err := plain.resolve(); err != nil || len(plain.ModelArgs) != 0 {
		t.Errorf("without the flag: %v %v", plain.ModelArgs, err)
	}
	if err := (&Options{Model: "glm", GPUs: 1, MaxModelLen: -1}).resolve(); err == nil {
		t.Error("a negative length was accepted")
	}
	// A number in the args of a container must be a string
	if !strings.Contains(manifestTemplate, "- {{ . | quote }}") {
		t.Error("the model arguments are not quoted")
	}
}

// The endpoint has no authentication, so the Service must never be a load balancer.
func TestServiceStaysInTheCluster(t *testing.T) {
	if !strings.Contains(manifestTemplate, "type: ClusterIP") || strings.Contains(manifestTemplate, "LoadBalancer") {
		t.Error("the Service of the model must be a ClusterIP")
	}
}

// Auto Mode and Karpenter use different label keys and node classes: mixing them leaves the Pod Pending.
func TestNodePoolBranches(t *testing.T) {
	auto, rest, found := strings.Cut(nodePool, "{{- else }}")
	if !found {
		t.Fatal("the NodePool has no Auto Mode branch")
	}
	if !strings.Contains(auto, "eks.amazonaws.com/instance-family") || !strings.Contains(auto, "kind: NodeClass") {
		t.Error("the Auto Mode branch must use the eks.amazonaws.com label and the NodeClass kind")
	}
	if !strings.Contains(rest, "karpenter.k8s.aws/instance-family") || !strings.Contains(rest, "kind: EC2NodeClass") {
		t.Error("the Karpenter branch must use the karpenter.k8s.aws label and the EC2NodeClass kind")
	}
}

// The defect: the Service "vllm" injected VLLM_PORT=tcp://<ip>:8000 and vLLM crashed at start.
func TestServiceLinksAreOff(t *testing.T) {
	if !strings.Contains(manifestTemplate, "enableServiceLinks: false") {
		t.Error("the Pod must not get the environment variables of the Service named vllm")
	}
}

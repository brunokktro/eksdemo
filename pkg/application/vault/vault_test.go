package vault

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/brunokktro/eksdemo/pkg/template"
	"sigs.k8s.io/yaml"
)

func render(t *testing.T, tmpl string, change func(*AppOptions)) string {
	t.Helper()
	options, _ := newOptions()
	if change != nil {
		change(options)
	}
	if err := options.PreInstall(); err != nil {
		t.Fatal(err)
	}
	out, err := (&template.TextTemplate{Template: tmpl}).Render(options)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Without --tls the values are, to the byte, the ones of before the flag existed.
func TestValuesWithoutTLSAreUnchanged(t *testing.T) {
	one := "---\nserver:\n\n  ha:\n    enabled: false\n    replicas: 1\n"
	if got := render(t, valuesTemplate, nil); got != one {
		t.Errorf("one replica:\n%q\nwant:\n%q", got, one)
	}

	three := `---
server:

  ha:
    enabled: true
    replicas: 3
    raft:
       enabled: true
       setNodeId: true
       config: |
          cluster_name = "vault-integrated-storage"
          storage "raft" {
             path    = "/vault/data/"
          }
          listener "tcp" {
             address = "[::]:8200"
             cluster_address = "[::]:8201"
             tls_disable = "true"
          }
          service_registration "kubernetes" {}
`
	if got := render(t, valuesTemplate, func(o *AppOptions) { o.Replicas = 3 }); got != three {
		t.Errorf("three replicas:\n%q\nwant:\n%q", got, three)
	}

	if got := render(t, tlsSecretTemplate, nil); strings.TrimSpace(got) != "" {
		t.Errorf("a Secret without --tls:\n%s", got)
	}
}

type values struct {
	Global struct {
		TLSDisable *bool `json:"tlsDisable"`
	} `json:"global"`
	Server struct {
		ExtraEnvironmentVars map[string]string `json:"extraEnvironmentVars"`
		Volumes              []struct {
			Name   string `json:"name"`
			Secret struct {
				SecretName string `json:"secretName"`
			} `json:"secret"`
		} `json:"volumes"`
		VolumeMounts []struct {
			Name      string `json:"name"`
			MountPath string `json:"mountPath"`
			ReadOnly  bool   `json:"readOnly"`
		} `json:"volumeMounts"`
		Standalone struct {
			Enabled bool   `json:"enabled"`
			Config  string `json:"config"`
		} `json:"standalone"`
		HA struct {
			Enabled  bool `json:"enabled"`
			Replicas int  `json:"replicas"`
			Raft     struct {
				Enabled bool   `json:"enabled"`
				Config  string `json:"config"`
			} `json:"raft"`
		} `json:"ha"`
	} `json:"server"`
}

func parse(t *testing.T, out string) values {
	t.Helper()
	var v values
	if err := yaml.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("the values are not YAML: %s\n%s", err, out)
	}
	return v
}

func checkTLSCommon(t *testing.T, v values, config string) {
	t.Helper()
	if v.Global.TLSDisable == nil || *v.Global.TLSDisable {
		t.Error("global.tlsDisable is not false, so the chart would probe over http")
	}
	if got := v.Server.ExtraEnvironmentVars["VAULT_CACERT"]; got != "/vault/userconfig/vault-tls/ca.crt" {
		t.Errorf("VAULT_CACERT = %q", got)
	}
	if len(v.Server.Volumes) != 1 || v.Server.Volumes[0].Secret.SecretName != "vault-tls" {
		t.Errorf("volumes: %+v", v.Server.Volumes)
	}
	if len(v.Server.VolumeMounts) != 1 || v.Server.VolumeMounts[0].MountPath != "/vault/userconfig/vault-tls" ||
		v.Server.VolumeMounts[0].Name != v.Server.Volumes[0].Name || !v.Server.VolumeMounts[0].ReadOnly {
		t.Errorf("volume mounts: %+v", v.Server.VolumeMounts)
	}
	for _, want := range []string{
		`tls_cert_file = "/vault/userconfig/vault-tls/tls.crt"`,
		`tls_key_file = "/vault/userconfig/vault-tls/tls.key"`,
		`address = "[::]:8200"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("the configuration of Vault does not have %s:\n%s", want, config)
		}
	}
	if strings.Contains(config, "tls_disable") {
		t.Errorf("the listener still has tls_disable:\n%s", config)
	}
}

func TestValuesWithTLSOneReplica(t *testing.T) {
	v := parse(t, render(t, valuesTemplate, func(o *AppOptions) { o.TLS, o.DryRun = true, true }))

	if !v.Server.Standalone.Enabled || v.Server.HA.Enabled {
		t.Errorf("standalone=%v ha=%v", v.Server.Standalone.Enabled, v.Server.HA.Enabled)
	}
	checkTLSCommon(t, v, v.Server.Standalone.Config)
	if !strings.Contains(v.Server.Standalone.Config, `storage "file"`) || !strings.Contains(v.Server.Standalone.Config, "ui = true") {
		t.Errorf("the configuration lost what the chart has by default:\n%s", v.Server.Standalone.Config)
	}
}

func TestValuesWithTLSThreeReplicas(t *testing.T) {
	v := parse(t, render(t, valuesTemplate, func(o *AppOptions) { o.TLS, o.DryRun, o.Replicas = true, true, 3 }))

	if !v.Server.HA.Enabled || v.Server.HA.Replicas != 3 || !v.Server.HA.Raft.Enabled || v.Server.Standalone.Enabled {
		t.Errorf("ha: %+v", v.Server.HA)
	}
	config := v.Server.HA.Raft.Config
	checkTLSCommon(t, v, config)

	for _, peer := range []string{"vault-0", "vault-1", "vault-2"} {
		if !strings.Contains(config, `leader_api_addr = "https://`+peer+`.vault-internal:8200"`) {
			t.Errorf("no retry_join for %s:\n%s", peer, config)
		}
	}
	if got := strings.Count(config, "retry_join {"); got != 3 {
		t.Errorf("%d retry_join blocks, want 3", got)
	}
	if got := strings.Count(config, `leader_ca_cert_file = "/vault/userconfig/vault-tls/ca.crt"`); got != 3 {
		t.Errorf("%d retry_join blocks with the certificate authority, want 3", got)
	}
	if strings.Contains(config, "http://") {
		t.Errorf("a plain address in the configuration:\n%s", config)
	}
}

func TestSecretOfADryRunHasNoKey(t *testing.T) {
	out := render(t, tlsSecretTemplate, func(o *AppOptions) { o.TLS, o.DryRun = true, true })

	if strings.Count(out, tlsPlaceholder) != 3 {
		t.Errorf("the dry run does not have the three placeholders:\n%s", out)
	}
	if strings.Contains(out, "LS0t") {
		t.Errorf("the dry run has a certificate or a key:\n%s", out)
	}
}

func TestSecretAndCertificates(t *testing.T) {
	out := render(t, tlsSecretTemplate, func(o *AppOptions) { o.TLS, o.Namespace = true, "secrets" })

	var secret struct {
		Kind     string `json:"kind"`
		Type     string `json:"type"`
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Data map[string]string `json:"data"`
	}
	if err := yaml.Unmarshal([]byte(out), &secret); err != nil {
		t.Fatalf("the Secret is not YAML: %s\n%s", err, out)
	}
	if secret.Kind != "Secret" || secret.Type != "kubernetes.io/tls" || secret.Metadata.Name != "vault-tls" ||
		secret.Metadata.Namespace != "secrets" {
		t.Errorf("secret: %+v", secret)
	}

	decode := func(key string) *pem.Block {
		raw, err := base64.StdEncoding.DecodeString(secret.Data[key])
		if err != nil {
			t.Fatalf("%s is not base64: %s", key, err)
		}
		block, rest := pem.Decode(raw)
		if block == nil || len(strings.TrimSpace(string(rest))) != 0 {
			t.Fatalf("%s is not one PEM block", key)
		}
		return block
	}

	ca, err := x509.ParseCertificate(decode("ca.crt").Bytes)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(decode("tls.crt").Bytes)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.ParseECPrivateKey(decode("tls.key").Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if !key.PublicKey.Equal(cert.PublicKey) {
		t.Error("the key is not the one of the certificate")
	}
	if !ca.IsCA || cert.IsCA {
		t.Errorf("ca.IsCA=%v cert.IsCA=%v", ca.IsCA, cert.IsCA)
	}

	roots := x509.NewCertPool()
	roots.AddCert(ca)
	// The names that a client inside the cluster calls Vault by, in the namespace of the install.
	for _, name := range []string{
		"vault", "vault.secrets", "vault.secrets.svc", "vault.secrets.svc.cluster.local", "vault-active.secrets.svc",
		"vault-0.vault-internal", "vault-2.vault-internal.secrets.svc.cluster.local", "localhost", "127.0.0.1",
	} {
		if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, DNSName: name}); err != nil {
			t.Errorf("the certificate is not good for %s: %s", name, err)
		}
	}
	// And not by the names of another namespace or of another Service.
	for _, name := range []string{"vault.vault.svc", "vault.default.svc", "other.secrets.svc", "example.com", "10.0.0.1"} {
		if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, DNSName: name}); err == nil {
			t.Errorf("the certificate is good for %s", name)
		}
	}
	// Not good with another authority.
	other, err := newCertificates("vault", "secrets", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(other.CA)
	otherCA, _ := x509.ParseCertificate(block.Bytes)
	otherRoots := x509.NewCertPool()
	otherRoots.AddCert(otherCA)
	if _, err := cert.Verify(x509.VerifyOptions{Roots: otherRoots, DNSName: "vault"}); err == nil {
		t.Error("the certificate is good with the authority of another install")
	}

	if left := time.Until(cert.NotAfter); left < 364*24*time.Hour || left > 366*24*time.Hour {
		t.Errorf("the certificate is good for %s, want a year", left)
	}
	if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, DNSName: "vault", CurrentTime: time.Now().Add(366 * 24 * time.Hour)}); err == nil {
		t.Error("the certificate is still good after its year")
	}
}

func TestPeers(t *testing.T) {
	o := &AppOptions{Replicas: 3}
	if got := strings.Join(o.Peers(), ","); got != "vault-0.vault-internal,vault-1.vault-internal,vault-2.vault-internal" {
		t.Errorf("peers = %s", got)
	}
}

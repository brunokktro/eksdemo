package vault

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"time"
)

// Docs: https://developer.hashicorp.com/vault/docs/configuration/listener/tcp#tls_cert_file
//       https://developer.hashicorp.com/vault/tutorials/kubernetes/kubernetes-minikube-tls

const (
	// The Secret with the certificate, and where the Pods of Vault have it.
	tlsSecretName = "vault-tls"
	tlsMountPath  = "/vault/userconfig/" + tlsSecretName

	// How long the certificates are good for. A demo does not live a year, and a Vault that does needs a
	// certificate from an authority that renews it.
	tlsValidity = 365 * 24 * time.Hour

	// What a dry run prints in the place of the certificate and of its key.
	tlsPlaceholder = "<generated at install>"
)

// certificates is what the Secret of the release has, as PEM.
type certificates struct {
	CA, Cert, Key []byte
}

// serverNames are the names that Vault is called by inside the cluster: its Services, and each Pod through
// the headless Service, which is how the Pods of a Raft cluster find each other.
func serverNames(release, namespace string) []string {
	names := []string{"localhost"}
	for _, svc := range []string{release, release + "-active", release + "-standby", release + "-internal", "*." + release + "-internal"} {
		names = append(names, svc, svc+"."+namespace, svc+"."+namespace+".svc", svc+"."+namespace+".svc.cluster.local")
	}
	return names
}

// newCertificates makes a certificate authority and, signed by it, the certificate of the Vault server. The
// key of the authority is not kept: nothing else is ever signed with it.
func newCertificates(release, namespace string, now time.Time) (*certificates, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generating the key of the certificate authority failed: %w", err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "eksdemo Vault CA", Organization: []string{"eksdemo"}},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(tlsValidity),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("creating the certificate authority failed: %w", err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generating the key of the server failed: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, fmt.Errorf("generating the serial number failed: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: release + "." + namespace + ".svc", Organization: []string{"eksdemo"}},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(tlsValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		// Client too: the Pods of a Raft cluster call each other with this certificate.
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:    serverNames(release, namespace),
		// The vault command inside the Pod calls the server on this address.
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caTemplate, &key.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("creating the certificate of the server failed: %w", err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("encoding the key of the server failed: %w", err)
	}

	return &certificates{
		CA:   pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		Cert: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		Key:  pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
	}, nil
}

// PreInstall makes the certificates of --tls. A dry run makes none: it prints a placeholder, so that no key
// is ever printed.
func (o *AppOptions) PreInstall() error {
	if !o.TLS {
		return nil
	}
	if o.DryRun {
		o.TLSCA, o.TLSCert, o.TLSKey = tlsPlaceholder, tlsPlaceholder, tlsPlaceholder
		return nil
	}

	certs, err := newCertificates(releaseName, o.Namespace, time.Now())
	if err != nil {
		return err
	}
	encode := base64.StdEncoding.EncodeToString
	o.TLSCA, o.TLSCert, o.TLSKey = encode(certs.CA), encode(certs.Cert), encode(certs.Key)

	return nil
}

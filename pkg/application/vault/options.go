package vault

import (
	"github.com/brunokktro/eksdemo/pkg/application"
	"github.com/brunokktro/eksdemo/pkg/cmd"
)

type AppOptions struct {
	application.ApplicationOptions
	Replicas int
	TLS      bool

	// With TLS: what the Secret of the release has, base64 encoded. Set by PreInstall.
	TLSCA, TLSCert, TLSKey string
}

// TLSMountPath is where the Pods of Vault have the certificate.
func (o *AppOptions) TLSMountPath() string { return tlsMountPath }

// TLSSecretName is the Secret with the certificate.
func (o *AppOptions) TLSSecretName() string { return tlsSecretName }

// Peers are the Pods of a Raft cluster, by the names they reach each other with.
func (o *AppOptions) Peers() []string {
	peers := make([]string, 0, o.Replicas)
	for i := 0; i < o.Replicas; i++ {
		peers = append(peers, releaseName+"-"+itoa(i)+"."+releaseName+"-internal")
	}
	return peers
}

func newOptions() (options *AppOptions, flags cmd.Flags) {
	options = &AppOptions{
		ApplicationOptions: application.ApplicationOptions{
			DefaultVersion: &application.LatestPrevious{
				LatestChart:   "0.35.0",
				Latest:        "v2.2.2",
				PreviousChart: "0.28.0",
				Previous:      "v1.16.1",
			},
			Namespace: "vault",
		},
		Replicas: 1,
	}

	flags = cmd.Flags{
		&cmd.IntFlag{
			CommandFlag: cmd.CommandFlag{
				Name:        "replicas",
				Description: "Number of replicas (3 recommended for High Availability)",
			},
			Option: &options.Replicas,
		},
		&cmd.BoolFlag{
			CommandFlag: cmd.CommandFlag{
				Name: "tls",
				Description: "Vault answers over TLS only, with a certificate that the install makes and signs with its own " +
					"authority, good for one year",
			},
			Option: &options.TLS,
		},
	}
	return
}

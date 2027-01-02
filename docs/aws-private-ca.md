# Certificates of AWS Private CA, and mutual TLS between two Pods

Show certificates for what is inside the cluster, signed by a certificate authority that you own in AWS, and two
Pods that prove who they are to each other with them.
[AWS Private CA](https://docs.aws.amazon.com/privateca/latest/userguide/PcaWelcome.html) keeps the key of the
authority, and the [AWS Private CA issuer](https://github.com/cert-manager/aws-privateca-issuer) is the plugin
of cert-manager that asks it to sign.

`eksdemo install aws-privateca-issuer` installs the plugin with an IAM role, and creates the cluster issuer
`aws-privateca`. The certificate authority is one of two:

* `--ca-arn <arn>`: one that exists. The role may use that one authority and no other.
* `--create-ca`: a new one for the demo, in a CloudFormation stack named after the cluster. It is a root
  authority in [short-lived certificate mode](https://docs.aws.amazon.com/privateca/latest/userguide/short-lived-certificates.html):
  certificates of 7 days at most, for about 50 USD a month while it exists, against 400 USD a month for a
  general purpose one. The role may use the authorities with the tag of the cluster.

Everything below was run on 2027-01-02 on a cluster with EKS Auto Mode (us-east-2, Kubernetes 1.37), with the
chart v1.14.0. The results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Install

```
eksdemo install cert-manager -c demo
eksdemo install aws-privateca-issuer -c demo --create-ca
```

In the run the install took 133 seconds, the stack of the authority included. Without cert-manager the install
is refused before it creates anything, with the command that installs it.

```
» kubectl get awspcaclusterissuer aws-privateca -o jsonpath='{.status.conditions[0].type}={.status.conditions[0].status}'
Ready=True
» aws acm-pca list-certificate-authorities --query 'CertificateAuthorities[].[Status,Type,UsageMode]' --output text
ACTIVE	ROOT	SHORT_LIVED_CERTIFICATE
```

## Two certificates

A Certificate of cert-manager names the issuer with its group and kind:

```yaml
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: server
  namespace: mtls-demo
spec:
  secretName: server-tls
  commonName: server.mtls-demo.svc
  dnsNames: [server.mtls-demo.svc, server]
  duration: 24h
  renewBefore: 8h
  privateKey: {algorithm: ECDSA, size: 256}
  usages: [server auth, client auth, digital signature]
  issuerRef:
    group: awspca.cert-manager.io
    kind: AWSPCAClusterIssuer
    name: aws-privateca
```

Apply it, and the same with `client` in the place of `server`. In the run both certificates were ready one
second after the apply. Each Secret has the certificate, its key and `ca.crt`, the certificate of the authority:

```
» kubectl -n mtls-demo get secret server-tls -o jsonpath='{.data.tls\.crt}' | base64 -d | openssl x509 -noout -subject -issuer -dates
subject=CN=server.mtls-demo.svc
issuer=O=eksdemo, CN=eksdemo demo
notBefore=Jan  2 17:24:24 2027 GMT
notAfter=Jan  3 17:39:24 2027 GMT
```

## Mutual TLS

A server that asks every client for a certificate of the same authority is a few lines of NGINX, with the
Secret `server-tls` mounted on `/tls`:

```
server {
  listen 8443 ssl;
  ssl_certificate /tls/tls.crt;
  ssl_certificate_key /tls/tls.key;
  ssl_client_certificate /tls/ca.crt;
  ssl_verify_client on;
  location / { return 200 "hello $ssl_client_s_dn\n"; }
}
```

From a Pod with the Secret `client-tls` mounted on `/tls`, three requests to the Service `server`:

| Request | Answer in the run |
|---|---|
| `curl --cacert /tls/ca.crt --cert /tls/tls.crt --key /tls/tls.key https://server.mtls-demo.svc:8443/` | `hello CN=client.mtls-demo.svc` |
| The same with no `--cert` and no `--key` | HTTP 400: the server refuses a client with no certificate |
| The same with no `--cacert` | curl exit 60: the client refuses a server it cannot check |

## What to point out during the demo

* **The key of the authority never reaches the cluster.** AWS Private CA signs. The cluster holds the keys of
  its own certificates, and the plugin holds an IAM role.
* **The role is narrow.** With `--create-ca` it reads `acm-pca:IssueCertificate`, `GetCertificate` and
  `DescribeCertificateAuthority` on the authorities whose tag `eksdemo.io/cluster` is the cluster. With
  `--ca-arn`, on that one ARN.
* **Short certificates, renewed by cert-manager.** A day here, with a renewal 8 hours before the end.

## Clean up

```
kubectl delete namespace mtls-demo
eksdemo uninstall aws-privateca-issuer -c demo --delete-dependencies
```

With `--delete-dependencies` the role and the stack of the authority go too. In the run the uninstall took 13
seconds, and the namespace, the two definitions of the plugin and the role were gone.

## Good to know

* AWS Private CA keeps a deleted authority for 30 days, in the state `DELETED`, in case it has to be restored.
  It is not billed in that state. It shows in `aws acm-pca list-certificate-authorities` until then.
* An authority is billed by the month, in proportion to the time it exists
  ([pricing](https://aws.amazon.com/private-ca/pricing/)). Delete the one of the demo when the demo ends.
* An authority given with `--ca-arn` is never deleted by the uninstall.
* On a cluster with a managed node group the demo was brought up and down through the [MCP server](mcp.md):
  cert-manager and the issuer with its authority in 270 seconds, and nothing left after it. The certificates and
  the mutual TLS above were run on EKS Auto Mode.
* Not run: `--ca-arn`, and a subordinate authority.

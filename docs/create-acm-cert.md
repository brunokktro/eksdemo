# Request and Validate a Public Certificate with AWS Certificate Manager (ACM)

Many `eksdemo` application installs have an option to expose the application via Kubernetes Ingress. The default Ingress option is with an Application Load Balancer (ALB) using the the AWS Load Balancer Controller. `eksdemo` requires every Ingress to have a fully qualified domain name (FQDN) and use TLS to secure the connection.

ALB integrates natively with AWS Certificate Manager (ACM) to configure TLS for incoming connections. `eksdemo` makes it easy to request and validate an ACM certificate with a single command.

1. [Prerequisites](#prerequisites)
2. [Create an ACM Certificate](#create-an-acm-certificate)
3. [(Optional) Inspect the ACM Certificate](#optional-inspect-the-acm-certificate)
4. [(Optional) Inspect the Hosted Zone Records](#optional-inspect-the-hosted-zone-records)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

You need an domain that you own configured as a hosted zone in Route 53. If you have a domain but it's not yet configured as a hosted zone, follow the following steps.

1. [Create a Hosted Zone in Route 53](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/migrate-dns-domain-inactive.html#migrate-dns-create-hosted-zone-domain-inactive)
2. [Update the domain registration to use Amazon Route 53 name servers](https://docs.aws.amazon.com/Route53/latest/DeveloperGuide/migrate-dns-domain-inactive.html#migrate-dns-update-domain-inactive)

## Create an ACM Certificate

The instructions below and in the following sections will refer to the domain as `<example.com>`. Please replace all instances of `example.com` with your Route 53 Hosted Zone.

Use the **`eksdemo create acm-certificate`** command to request an ACM certificate and automatically validate the certificate by adding a CNAME record to the Route 53 hosted zone. In this tutorial we will create a wildcard certificate that can be used across many application installs. **Replace `<example.com>` with your Route 53 Hosted Zone.**

```
» eksdemo create acm-certificate "*.<example.com>"
Creating ACM Certificate request for: *.example.com.......done
Created ACM Certificate Id: baa65e17-1b00-40cf-a5c4-1ada7a98ebce
Validating domain "*.example.com" using hosted zone "example.com"
Waiting for certificate to be issued.......done
```

`eksdemo` requests the ACM certificate, adds the necessary CNAME record entries to your Hosted Zone to validate the certificate and waits for the certificate to be issued.

## (Optional) Inspect the ACM Certificate

Use the **`eksdemo get acm-certificate`** command to view your ACM certificates.

```
» eksdemo get acm-certificate
+------------+--------------------------------------+---------------+--------+--------+
|    Age     |                  Id                  |     Name      | Status | In Use |
+------------+--------------------------------------+---------------+--------+--------+
| 32 seconds | baa65e17-1b00-40cf-a5c4-1ada7a98ebce | *.example.com | ISSUED | No     |
+------------+--------------------------------------+---------------+--------+--------+
```

To view the details of the ACM certificate, use the `-o yaml` output option. Remember to replace `<example.com>` with your Route 53 Hosted Zone.

```
» eksdemo get acm "*.<example.com>" -o yaml
- CertificateArn: arn:aws:acm:us-east-2:123456789012:certificate/baa65e17-1b00-40cf-a5c4-1ada7a98ebce
  CertificateAuthorityArn: null
  CreatedAt: "2026-12-16T14:11:19.157Z"
  DomainName: '*.example.com'
  DomainValidationOptions:
  - DomainName: '*.example.com'
    ResourceRecord:
      Name: _5bfd226fb6d6c96ac664c9bab3629ee5.example.com.
      Type: CNAME
      Value: _845988a951df17bbf40e3808f902035e.wzccmgtwzk.acm-validations.aws.
    ValidationDomain: '*.example.com'
    ValidationEmails: null
    ValidationMethod: DNS
    ValidationStatus: SUCCESS
  ExtendedKeyUsages:
  - Name: TLS_WEB_SERVER_AUTHENTICATION
    OID: 1.3.6.1.5.5.7.3.1
  FailureReason: ""
  ImportedAt: null
  InUseBy: []
  IssuedAt: "2026-12-16T14:11:48.939Z"
  Issuer: Amazon
  KeyAlgorithm: RSA-2048
  KeyUsages:
  - Name: DIGITAL_SIGNATURE
  - Name: KEY_ENCIPHERMENT
  NotAfter: "2027-07-02T14:11:37Z"
  NotBefore: "2026-12-16T13:11:37Z"
  Options:
    CertificateTransparencyLoggingPreference: ENABLED
  RenewalEligibility: INELIGIBLE
  RenewalSummary: null
  RevocationReason: ""
  RevokedAt: null
  Serial: 41:ca:79:f0:b4:b8:d1:41:9a:e4:ef:27:3d:64:30:8f
  SignatureAlgorithm: SHA256WITHRSA
  Status: ISSUED
  Subject: CN=*.example.com
  SubjectAlternativeNames:
  - '*.example.com'
  Type: AMAZON_ISSUED
```

## (Optional) Inspect the Hosted Zone Records

Use the **`eksdemo get hosted-zone`** command to view your Route 53 hosted zones.

```
» eksdemo get hosted-zone
+-------------+--------+---------+-----------------------+
|    Name     |  Type  | Records |        Zone Id        |
+-------------+--------+---------+-----------------------+
| example.com | Public |      22 | Z02271251XK7NRZXF49A8 |
+-------------+--------+---------+-----------------------+
```

To view the DNS records in the hosted zone, use the **`eksdemo get dns-record -z <hosted-zone>`** command. Remember to replace `<example.com>` with your Route 53 Hosted Zone.

```
» eksdemo get dns-records -z <example.com>
+-----------------------------------------------+-------+----------------------+
|                     Name                      | Type  |        Value         |
+-----------------------------------------------+-------+----------------------+
| example.com                                   | NS    | ns-1605.awsdns-08... |
|                                               |       | ns-141.awsdns-17.... |
|                                               |       | ns-944.awsdns-54.... |
|                                               |       | ns-1075.awsdns-06... |
| example.com                                   | SOA   | ns-1605.awsdns-08... |
|                                               |       | awsdns-hostmaster... |
|                                               |       | 1 7200 900 120960... |
| _5bfd226fb6d6c96ac664c9bab3629ee5.example.com | CNAME | _845988a951df17bb... |
| a-game2048.example.com                        | TXT   | "heritage=externa... |
| a-harbor.example.com                          | TXT   | "heritage=externa... |
| a-kprom.example.com                           | TXT   | "heritage=externa... |
| a-kubecost.example.com                        | TXT   | "heritage=externa... |
| aaaa-game2048.example.com                     | TXT   | "heritage=externa... |
| aaaa-harbor.example.com                       | TXT   | "heritage=externa... |
| aaaa-kprom.example.com                        | TXT   | "heritage=externa... |
| aaaa-kubecost.example.com                     | TXT   | "heritage=externa... |
| game2048.example.com                          | A     | k8s-ingressn-ingr... |
| game2048.example.com                          | AAAA  | k8s-ingressn-ingr... |
| harbor.example.com                            | A     | k8s-ingressn-ingr... |
| harbor.example.com                            | AAAA  | k8s-ingressn-ingr... |
| kprom.example.com                             | A     | k8s-monitori-graf... |
| kprom.example.com                             | AAAA  | k8s-monitori-graf... |
| kubecost.example.com                          | A     | k8s-ingressn-ingr... |
| kubecost.example.com                          | AAAA  | k8s-ingressn-ingr... |
+-----------------------------------------------+-------+----------------------+
```

To view details and the raw API output you can re-run the command with the `-o yaml` output flag. You can also choose to delete the CNAME validation record with the **`eksdemo delete dns-record <name>`** command. Note this will prevent the certificate from being automatically renewed.
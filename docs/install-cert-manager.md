# Install cert-manager

[cert-manager](https://cert-manager.io/) is a X.509 certificate controller for Kubernetes. It obtains certificates from a variety of Issuers and ensure the certificates are valid and up-to-date. The `eksdemo` install includes a `ClusterIssuer` configured to create [Let's Encrypt](https://letsencrypt.org/) certificates.

cert-manager should be used when you want to expose an `eksdemo` application using Ingress using an Ingress Controller other than the AWS Load Balancer Controller. All `eksdemo` Ingress configurations use HTTPS and cert-manager will create the certificate for the Ingress Controller to use.

1. [Prerequisites](#prerequisites)
2. [Install cert-manager](#install-cert-manager-1)
3. [(Optional) Create a certificate](#optional-create-a-certificate)

The outputs on this page are from a run on 2026-12-16 in us-east-2, on Kubernetes 1.37 with `eksdemo` 0.24.0.

## Prerequisites

This tutorial requires an EKS cluster with an [IAM OIDC provider configured](https://docs.aws.amazon.com/eks/latest/userguide/enable-iam-roles-for-service-accounts.html) to support IAM Roles for Service accounts (IRSA).

You can use any `eksctl` created cluster or create your cluster with `eksdemo`.

```
» eksdemo create cluster blue
```

See the [Create Cluster documentation](/docs/create-cluster.md) for configuration options.

## Install cert-manager

This section walks through the process of installing cert-manager. The command for performing the installation is:
**`eksdemo install cert-manager -c <cluster-name>`**

Let's explore the dry run output with the `--dry-run` flag. The syntax for the command is: **`eksdemo install cert-manager -c <cluster-name> --dry-run`**. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install cert-manager -c <cluster-name> --dry-run
Creating 1 dependencies for cert-manager
Creating dependency: cert-manager-irsa

Eksctl Resource Manager Dry Run:
eksctl create iamserviceaccount -f - --approve
---
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: blue
  region: us-east-2
  tags:
    eksdemo.io/version: 0.24.0

iam:
  withOIDC: true
  serviceAccounts:
  - metadata:
      name: cert-manager
      namespace: cert-manager
    roleName: eksdemo.us-east-2.blue.cert-manager.cert-manager
    roleOnly: true
    attachPolicy:
      Version: '2012-10-17'
      Statement:
      - Effect: Allow
        Action:
        - route53:GetChange
        Resource: arn:aws:route53:::change/*
      - Effect: Allow
        Action:
        - route53:ChangeResourceRecordSets
        - route53:ListResourceRecordSets
        Resource: arn:aws:route53:::hostedzone/*
      - Effect: Allow
        Action: route53:ListHostedZonesByName
        Resource: "*"
      

Helm Installer Dry Run:
+---------------------+----------------------------+
| Application Version | v1.21.3                    |
| Chart Version       | 1.21.3                     |
| Chart Repository    | https://charts.jetstack.io |
| Chart Name          | cert-manager               |
| Release Name        | cert-manager               |
| Namespace           | cert-manager               |
| Wait                | false                      |
+---------------------+----------------------------+
Set Values: []
Values File:
---
crds:
  enabled: true
replicaCount: 1
image:
  tag: v1.21.3
serviceAccount:
  name: cert-manager
  annotations:
    eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/eksdemo.us-east-2.blue.cert-manager.cert-manager

Creating 1 post-install resources for cert-manager
Creating post-install resource: cert-manager-cluster-issuer

Kubernetes Resource Manager Dry Run:
---
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt-prod
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    privateKeySecretRef:
      name: letsencrypt-prod
    solvers:
    - dns01:
        route53:
          region: us-east-2
```

From the `--dry-run` output above, you can see there are three steps to the install:
* Create an IAM Role for Service Accounts (IRSA) for the cert-manager controller
* Install the cert-manager Helm chart
* Create a `ClusterIssuer` custom resource named "letsencrypt-prod"

The cert-manager install will be ready to immediately create certificates using Let's Encrypt. The IRSA role enables the controller to update Route 53 with records that Let's Encrypt requires for domain validation. Let's proceed with installing cert-manager. Replace `<cluster-name>` with the name of your EKS cluster.

```
» eksdemo install cert-manager -c <cluster-name>
Creating 1 dependencies for cert-manager
Creating dependency: cert-manager-irsa
2026-12-16 09:36:02 [ℹ]  4 existing iamserviceaccount(s) (awslb/aws-load-balancer-controller,external-dns/external-dns,karpenter/karpenter,kube-system/ebs-csi-controller-sa) will be excluded
2026-12-16 09:36:02 [ℹ]  1 iamserviceaccount (cert-manager/cert-manager) was included (based on the include/exclude rules)
2026-12-16 09:36:02 [!]  serviceaccounts that exist in Kubernetes will be excluded, use --override-existing-serviceaccounts to override
2026-12-16 09:36:02 [ℹ]  1 task: { create IAM role for serviceaccount "cert-manager/cert-manager" }
2026-12-16 09:36:02 [ℹ]  building iamserviceaccount stack "eksctl-blue-addon-iamserviceaccount-cert-manager-cert-manager"
2026-12-16 09:36:02 [ℹ]  deploying stack "eksctl-blue-addon-iamserviceaccount-cert-manager-cert-manager"
2026-12-16 09:36:02 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-cert-manager-cert-manager"
2026-12-16 09:36:33 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-cert-manager-cert-manager"
2026-12-16 09:37:31 [ℹ]  waiting for CloudFormation stack "eksctl-blue-addon-iamserviceaccount-cert-manager-cert-manager"
Downloading Chart: https://charts.jetstack.io/charts/cert-manager-v1.21.3.tgz
Helm installing...
2026/12/16 09:37:43 creating 1 resource(s)
2026/12/16 09:37:45 creating 46 resource(s)
2026/12/16 09:37:48 Starting delete for "cert-manager-startupapicheck" ServiceAccount
2026/12/16 09:37:48 Ignoring delete failure for "cert-manager-startupapicheck" /v1, Kind=ServiceAccount: serviceaccounts "cert-manager-startupapicheck" not found
2026/12/16 09:37:48 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:37:49 creating 1 resource(s)
2026/12/16 09:37:49 Starting delete for "cert-manager-startupapicheck:create-cert" Role
2026/12/16 09:37:49 Ignoring delete failure for "cert-manager-startupapicheck:create-cert" rbac.authorization.k8s.io/v1, Kind=Role: roles.rbac.authorization.k8s.io "cert-manager-startupapicheck:create-cert" not found
2026/12/16 09:37:49 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:37:50 creating 1 resource(s)
2026/12/16 09:37:50 Starting delete for "cert-manager-startupapicheck:create-cert" RoleBinding
2026/12/16 09:37:51 Ignoring delete failure for "cert-manager-startupapicheck:create-cert" rbac.authorization.k8s.io/v1, Kind=RoleBinding: rolebindings.rbac.authorization.k8s.io "cert-manager-startupapicheck:create-cert" not found
2026/12/16 09:37:51 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:37:52 creating 1 resource(s)
2026/12/16 09:37:52 Starting delete for "cert-manager-startupapicheck" Job
2026/12/16 09:37:52 Ignoring delete failure for "cert-manager-startupapicheck" batch/v1, Kind=Job: jobs.batch "cert-manager-startupapicheck" not found
2026/12/16 09:37:52 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:37:53 creating 1 resource(s)
2026/12/16 09:37:53 Watching for changes to Job cert-manager-startupapicheck with timeout of 5m0s
2026/12/16 09:37:53 Add/Modify event for cert-manager-startupapicheck: ADDED
2026/12/16 09:37:53 cert-manager-startupapicheck: Jobs active: 1, jobs failed: 0, jobs succeeded: 0
2026/12/16 09:37:56 Add/Modify event for cert-manager-startupapicheck: MODIFIED
2026/12/16 09:37:56 cert-manager-startupapicheck: Jobs active: 1, jobs failed: 0, jobs succeeded: 0
2026/12/16 09:38:02 Add/Modify event for cert-manager-startupapicheck: MODIFIED
2026/12/16 09:38:02 cert-manager-startupapicheck: Jobs active: 1, jobs failed: 0, jobs succeeded: 0
2026/12/16 09:38:03 Add/Modify event for cert-manager-startupapicheck: MODIFIED
2026/12/16 09:38:03 cert-manager-startupapicheck: Jobs active: 0, jobs failed: 0, jobs succeeded: 0
2026/12/16 09:38:03 Add/Modify event for cert-manager-startupapicheck: MODIFIED
2026/12/16 09:38:03 Starting delete for "cert-manager-startupapicheck" Job
2026/12/16 09:38:03 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:38:03 Starting delete for "cert-manager-startupapicheck:create-cert" RoleBinding
2026/12/16 09:38:04 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:38:04 Starting delete for "cert-manager-startupapicheck:create-cert" Role
2026/12/16 09:38:04 beginning wait for 1 resources to be deleted with timeout of 5m0s
2026/12/16 09:38:04 Starting delete for "cert-manager-startupapicheck" ServiceAccount
2026/12/16 09:38:05 beginning wait for 1 resources to be deleted with timeout of 5m0s
Using chart version "v1.21.3", installed "cert-manager" version "v1.21.3" in namespace "cert-manager"
NOTES:
cert-manager v1.21.3 has been deployed successfully!

In order to begin issuing certificates, you will need to set up a ClusterIssuer
or Issuer resource (for example, by creating a 'letsencrypt-staging' issuer).

More information on the different types of issuers and how to configure them
can be found in our documentation:

https://cert-manager.io/docs/configuration/

For information on how to configure cert-manager to automatically provision
Certificates for Ingress resources, take a look at the `ingress-shim`
documentation:

https://cert-manager.io/docs/usage/ingress/

For information on how to configure cert-manager to automatically provision
Certificates for Gateway API resources, take a look at the `gateway resource`
documentation:

https://cert-manager.io/docs/usage/gateway/
Creating 1 post-install resources for cert-manager
Creating post-install resource: cert-manager-cluster-issuer
Creating ClusterIssuer "letsencrypt-prod"
```

## (Optional) Create a certificate

To test the cert-manager install you can create a test certificate. You will need a Route 53 hosted zone configured with a domain that you own. Choose a domain you would like for your certificate. Replace `<example.com>` with you domain.

```
export TEST_DOMAIN=test.<example.com>
```

Then create a Certificate resource.

```
cat <<EOF | kubectl apply -f -
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: test
spec:
  secretName: test-cert-tls
  dnsNames:
    - $TEST_DOMAIN
  issuerRef:
    name: letsencrypt-prod
    kind: ClusterIssuer
EOF
```

You can run `kubectl get cert` to view the status of your Certificate.

```
» kubectl get cert
NAME   READY   SECRET          AGE
test   False   test-cert-tls   4s
```

It will take a few minutes for Let's Encrypt to validate the certificate. Confirm that the Route 53 records were created for validations using the **`eksdemo get dns-record -z <hosted-zone>`** command. Below we use the `records` alias for the command. Replace <example.com> with you domain.

```
» eksdemo get records -z <example.com>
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
| aaaa-game2048.example.com                     | TXT   | "heritage=externa... |
| game2048.example.com                          | A     | k8s-game2048-ingr... |
| game2048.example.com                          | AAAA  | k8s-game2048-ingr... |
| _acme-challenge.test.example.com              | TXT   | "dIaJ5GUWjEwtyko_... |
+-----------------------------------------------+-------+----------------------+
```

The record starting with `_acme-challenge` is the validation record. cert-manager will delete it after the certificate is created. After a few minutes check the Certificate again.

```
» kubectl get cert
NAME   READY   SECRET          AGE
test   True    test-cert-tls   101s
```

Congratulations, the certificate was created!
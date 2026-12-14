# Backup and restore with Velero

Show that an application can be brought back after it was deleted: back up a namespace to Amazon S3, delete the
namespace, and restore it.

* [Velero](https://velero.io/) backs up Kubernetes resources and restores them.
* `eksdemo install velero` creates what Velero needs in the account: the S3 bucket `eksdemo-<account>-velero`
  and an IAM role for its Pod.

Everything below was run on 2026-12-13 on a real cluster (us-east-2, Kubernetes 1.35, Velero v1.18.2). The
results are in [VALIDATED-DEMOS.md](VALIDATED-DEMOS.md).

## Steps

1. Create a cluster, or reuse one, and install Velero. The backup location must be `Available`.

```
eksdemo create cluster demo
eksdemo install velero -c demo
kubectl -n velero get backupstoragelocation
```

2. Install an application and leave something of your own in its namespace.

```
eksdemo install example-podinfo -c demo
kubectl -n podinfo create configmap demo-note --from-literal=note="written before the backup"
```

3. Back up the namespace.

```
cat <<EOF | kubectl apply -f -
apiVersion: velero.io/v1
kind: Backup
metadata:
  name: demo
  namespace: velero
spec:
  includedNamespaces: [podinfo]
  ttl: 24h0m0s
EOF
kubectl -n velero get backup demo -o jsonpath='{.status.phase}{"\n"}'
```

In the run the backup was `Completed` after 14 seconds, with 18 items, and its files were in the bucket:

```
aws s3 ls s3://eksdemo-<account>-velero/backups/demo/
```

4. Lose the application.

```
kubectl delete namespace podinfo
```

5. Restore it.

```
cat <<EOF | kubectl apply -f -
apiVersion: velero.io/v1
kind: Restore
metadata:
  name: demo
  namespace: velero
spec:
  backupName: demo
EOF
kubectl -n velero get restore demo -o jsonpath='{.status.phase}{"\n"}'
kubectl -n podinfo get deployments,configmap
```

In the run the restore was `Completed` after 15 seconds. The Deployment was running again, as a new object, and
the ConfigMap had the note that was written before the backup.

6. Clean up.

```
kubectl -n velero delete restore demo
kubectl -n velero delete backup demo
eksdemo uninstall example-podinfo -c demo
eksdemo uninstall velero -c demo --delete-dependencies
aws s3 rb s3://eksdemo-<account>-velero --force
```

## What to point out during the demo

* **The backup is outside the cluster.** It is in Amazon S3, so it survives the cluster.
* **It restores what was there, not what the chart would install.** The ConfigMap that was created by hand
  comes back with the rest.
* **The restore creates new objects.** It is a recovery of the definitions, in a namespace that no longer
  existed.

## Good to know

* The example has no volumes. A backup of volumes needs the EBS CSI driver and its snapshot support, which this
  demo does not cover.
* `eksdemo uninstall velero --delete-dependencies` removes the IAM role and says that the bucket has to be
  deleted by hand, which is the last command above.
* The bucket name carries the account and not the cluster: two clusters of one account that run Velero write to
  the same bucket.

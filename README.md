# DB Operator

A Kubernetes operator that manages PostgreSQL clusters through a `PostgresCluster` custom resource, with optional Prometheus exporter sidecars, S3 backup CronJobs, Helm packaging, and ArgoCD manifests.

[![CI Pipeline](https://github.com/irfanjat/db-operator/actions/workflows/ci.yaml/badge.svg)](https://github.com/irfanjat/db-operator/actions)

## Overview

DB Operator extends the Kubernetes API with the `db.irfanali.dev/v1alpha1` `PostgresCluster` resource. The controller reconciles each resource into:

- a credentials `Secret` with a generated password
- a `Service` for PostgreSQL
- a `StatefulSet` with a persistent volume claim template
- an optional `postgres-exporter` sidecar for monitoring
- an optional backup `CronJob` that runs `pg_dump` and uploads to S3
- status fields for ready instances, phase, and service endpoint
- finalizer-based cleanup of owned resources

**Current status:** the CRD, controller, Helm chart, monitoring manifests, and CI pipeline are present. The project is a working reference implementation, not a production HA database platform. Backups require AWS credentials supplied to the backup pod (for example IRSA), and `retentionDays` is accepted by the API but not yet enforced by the controller. Custom metric definitions exist in `internal/metrics`, but they are not imported or updated by the reconciler. The repository currently has no Go test files, so `go test ./...` compiles packages without running tests.

## Architecture

```mermaid
flowchart TB
    CR[PostgresCluster CR] --> OP[db-operator manager]

    OP --> SEC[Secret: postgres credentials]
    OP --> SVC[Service: PostgreSQL]
    OP --> STS[StatefulSet + PVC template]
    OP --> STAT[Status: phase, ready instances, endpoint]

    STS --> PG[PostgreSQL pods]
    STS -. monitoring.enabled .-> EXP[postgres-exporter sidecar]
    OP -. backup.enabled .-> CJ[Backup CronJob]
    CJ --> S3[(S3 bucket)]

    OP --> MET[Metrics endpoint :8080]
    OP --> HEALTH[Health probes :8081]
```

## Tech Stack

- Go 1.23 with `controller-runtime` v0.19
- Kubernetes 1.31 API libraries and CRD generation markers
- Helm 3 chart and ArgoCD application manifests
- PostgreSQL and `postgres-exporter`
- Prometheus alerting rules and a Grafana dashboard definition
- GitHub Actions, Docker Buildx, golangci-lint, Trivy

## Prerequisites

- A Kubernetes cluster: kind, minikube, or a managed cluster such as EKS
- `kubectl`
- Go 1.23+ for local builds and tests
- Docker for building the operator image
- Helm 3 for the Helm install path
- An S3 bucket and working AWS credentials in the cluster if you enable backups
- Optional: ArgoCD for GitOps deployment

## Quick Start

### Build and test locally

```bash
make build     # compile bin/manager
make test      # go test ./...
make lint      # golangci-lint run ./...
```

### Deploy to a kind cluster

```bash
make kind-deploy
make sample
```

`kind-deploy` creates the kind cluster, builds the Docker image, loads it into kind, installs the CRDs, creates the operator namespace, and applies RBAC and the manager deployment.

### Install with kubectl

```bash
kubectl create namespace db-operator-system
kubectl apply -f config/crd/
kubectl apply -f config/rbac/
kubectl apply -f config/manager/
```

The manager deployment uses `irfanjat/db-operator:latest`. Build and load or push your own image if that tag is not available in your cluster.

### Install with Helm

The chart does not currently create the CRD, so install it first:

```bash
kubectl apply -f config/crd/
helm upgrade --install db-operator ./helm/db-operator
```

### Install with ArgoCD

Install the CRD before syncing the applications, otherwise the `PostgresCluster` sample may be rejected:

```bash
kubectl apply -f config/crd/
kubectl apply -f deploy/argocd/
```

## Create a PostgreSQL Cluster

Edit the sample before applying it: choose a `storageClass` that exists in your cluster and point `backup.s3Bucket` / `backup.s3Region` at a real bucket if backups are enabled.

```yaml
apiVersion: db.irfanali.dev/v1alpha1
kind: PostgresCluster
metadata:
  name: my-postgres
spec:
  version: "16"
  instances: 1
  storage:
    size: 10Gi
  backup:
    enabled: true
    schedule: "0 2 * * *"
    s3Bucket: my-backup-bucket
    s3Region: us-east-1
  monitoring:
    enabled: true
```

```bash
kubectl apply -f my-cluster.yaml
kubectl get pgc my-postgres
```

Connect to the database:

```bash
# Read the generated credentials
kubectl get secret my-postgres-credentials \
  -o jsonpath="{.data.postgres-password}" | base64 -d

# Forward the PostgreSQL service
kubectl port-forward svc/my-postgres 5432:5432

# Connect with psql
psql -h localhost -U pgadmin -d appdb
```

The credentials secret also contains `postgres-user` and `postgres-database` keys.

## API Reference

### PostgresClusterSpec

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `version` | string | yes | PostgreSQL version such as `"16"` or `"15"` (two digits). |
| `instances` | int32 | yes | Number of StatefulSet replicas, 1-10. |
| `storage` | object | yes | Storage configuration. |
| `storage.size` | string | yes | PVC size such as `10Gi`. |
| `storage.storageClass` | string | no | StorageClass name; empty uses the cluster default. |
| `resources` | object | no | CPU and memory requests/limits for the PostgreSQL container. |
| `backup` | object | no | S3 backup configuration. |
| `backup.enabled` | bool | no | Create the backup CronJob. |
| `backup.schedule` | string | no | Cron schedule; defaults to `0 2 * * *`. |
| `backup.s3Bucket` | string | yes when backup is set | S3 bucket for dumps. |
| `backup.s3Region` | string | yes when backup is set | AWS region for the bucket. |
| `backup.retentionDays` | int32 | no | Retention value in the API; not yet enforced. |
| `monitoring` | object | no | Prometheus exporter sidecar configuration. |
| `monitoring.enabled` | bool | no | Add the `postgres-exporter` sidecar. |
| `monitoring.exporterResources` | object | no | Requests/limits for the exporter container. |
| `pgConfig` | map[string]string | no | PostgreSQL configuration overrides (stored in the API; see limitations). |
| `imagePullSecrets` | []string | no | Image pull secrets for private registries. |

### Status

| Field | Description |
|-------|-------------|
| `phase` | `Pending`, `Progressing`, `Running`, or other CRD-defined phase values. |
| `readyInstances` | Ready StatefulSet replicas. |
| `serviceEndpoint` | In-cluster service DNS name and port. |
| `conditions` | Standard Kubernetes conditions. |
| `observedGeneration` | Last observed resource generation. |

## Monitoring

The operator serves controller-runtime metrics and health probes on ports `8080` and `8081`. Metric definitions for cluster counts, instance counts, storage, reconcile duration, and reconcile errors live in `internal/metrics/metrics.go`.

Deploy Prometheus and Grafana:

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install prometheus prometheus-community/kube-prometheus-stack

kubectl apply -f monitoring/prometheus-rules.yaml
```

Import `monitoring/grafana-dashboard.json` into Grafana. Because the custom metric definitions are not wired into the reconciler yet, alerts based on those metric names will stay inactive until the package is imported and the metrics are recorded.

## CI/CD

The GitHub Actions workflow (`.github/workflows/ci.yaml`) runs:

1. **Lint** with golangci-lint
2. **Test** with `go vet` and `go test ./...`
3. **Build** the Linux binary and upload it as an artifact
4. **Docker** build and push on `main` (requires `DOCKER_USERNAME` and `DOCKER_PASSWORD`)
5. **Helm lint** with `helm lint`
6. **Trivy** scan on `main`

The Docker push and Trivy jobs are skipped for pull requests.

## Makefile Targets

```bash
make build          # Build the operator binary
make test           # Run Go tests
make lint           # Run golangci-lint
make docker-build   # Build the Docker image
make kind-deploy    # Create kind cluster, load image, deploy
make helm-install   # Install the Helm chart
make sample         # Apply the sample PostgresCluster
make manifests      # Regenerate CRD manifests with controller-gen
```

## Project Structure

```text
.
├── api/v1alpha1/              # CRD Go types and scheme registration
├── config/
│   ├── crd/                   # PostgresCluster CRD manifest
│   ├── manager/               # Operator Deployment
│   ├── rbac/                  # ServiceAccount, roles, bindings
│   └── samples/               # Sample PostgresCluster
├── controllers/               # Reconciliation logic
├── deploy/argocd/             # ArgoCD Applications
├── helm/db-operator/          # Helm chart
├── internal/
│   ├── backup/                # S3 backup helper library (not currently wired)
│   ├── metrics/               # Prometheus metric definitions
│   └── postgres/              # PostgreSQL SQL helper
├── monitoring/                # Prometheus rules and Grafana dashboard
├── .github/workflows/ci.yaml  # CI pipeline
├── Dockerfile
├── Makefile
└── main.go
```

## Limitations and Roadmap

- No automated failover or streaming replication configuration; multiple replicas are separate PostgreSQL pods behind one service.
- Backup retention is not enforced, and the backup CronJob requires AWS credentials and network access to S3.
- `pgConfig` is accepted by the API but not rendered into `postgresql.conf`.
- Custom metrics are defined but not yet recorded by the reconciler.
- No Go unit tests are present yet.
- Planned: Patroni/pgAutoFailover, PgBouncer, restore from S3, TLS, and horizontal read replicas.

## Author

Irfan Ali - [irfanali.cloud@gmail.com](mailto:irfanali.cloud@gmail.com) - [github.com/irfanjat](https://github.com/irfanjat)

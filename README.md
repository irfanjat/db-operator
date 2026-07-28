# DB Operator 🗄️

**A Kubernetes operator for PostgreSQL cluster management with automated S3 backups, Prometheus monitoring, and GitOps deployment.**

[![CI Pipeline](https://github.com/irfanjat/db-operator/actions/workflows/ci.yaml/badge.svg)](https://github.com/irfanjat/db-operator/actions)

## Why This Project?

Most DevOps candidates demonstrate Terraform + CI/CD + Kubernetes — standard skills that blend together. This project proves you understand the **Kubernetes control plane** itself by building a custom controller that extends the Kubernetes API.

### What makes it impressive!

- **Go + controller-runtime** — production-grade operator framework used by the CNCF ecosystem
- **Custom CRDs** — extends Kubernetes API with custom resource types and reconciliation
- **Stateful workload management** — StatefulSets, PersistentVolumeClaims, Services, Secrets
- **S3 backup integration** — automated database backups with retention policy
- **Prometheus metrics** — custom metrics and alerting rules for operational visibility
- **GitOps ready** — Helm chart + ArgoCD application manifests
- **Full CI/CD** — lint, test, build, Docker push, Trivy security scan

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    Kubernetes Cluster                    │
│                                                          │
│  ┌──────────────┐      ┌───────────────────────────┐    │
│  │  DB Operator  │      │  PostgresCluster CR       │    │
│  │  (Deployment) │◄─────│  apiVersion: db.irfanali  │    │
│  │               │      │  kind: PostgresCluster    │    │
│  └──────┬───────┘      └───────────────────────────┘    │
│         │                                                 │
│         │ reconciles                                      │
│         ▼                                                 │
│  ┌─────────────────────────────────────────────┐         │
│  │              PostgreSQL Cluster              │         │
│  │                                               │         │
│  │  ┌──────────┐  ┌──────────┐  ┌──────────┐   │         │
│  │  │  PG Pod   │  │  PG Pod   │  │  PG Pod   │   │         │
│  │  │  +metrics │  │  +metrics │  │  +metrics │   │         │
│  │  └─────┬────┘  └─────┬────┘  └─────┬────┘   │         │
│  │        │              │              │        │         │
│  │  ┌─────┴──────────────┴──────────────┴────┐   │         │
│  │  │          StatefulSet + PVC             │   │         │
│  │  └────────────────────────────────────────┘   │         │
│  └─────────────────────────────────────────────┘         │
│         │                                                 │
│         ▼                                                 │
│  ┌──────────────────────────────────────┐                │
│  │  Backup CronJob ──► S3 Bucket        │                │
│  └──────────────────────────────────────┘                │
└─────────────────────────────────────────────────────────┘
```

## Quick Start

### Prerequisites

- Kubernetes cluster (kind, minikube, or EKS)
- Helm CLI or kubectl
- S3 bucket for backups (optional)

### Option 1: Install via kubectl

```bash
# 1. Install CRDs
kubectl apply -f config/crd/

# 2. Create namespace and RBAC
kubectl create ns db-operator-system
kubectl apply -f config/rbac/

# 3. Deploy the operator
kubectl apply -f config/manager/

# 4. Create a PostgreSQL cluster
kubectl apply -f config/samples/
```

### Option 2: Install via Helm

```bash
helm upgrade --install db-operator ./helm/db-operator
```

### Option 3: Install via ArgoCD

```bash
kubectl apply -f deploy/argocd/
```

## Create a PostgreSQL Cluster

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
```

Connect to the database:

```bash
# Get credentials
kubectl get secret my-postgres-credentials -o jsonpath="{.data.postgres-password}" | base64 -d

# Port-forward
kubectl port-forward statefulset/my-postgres 5432:5432

# Connect
psql -h localhost -U pgadmin -d appdb
```

## API Reference

### PostgresClusterSpec

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `version` | string | ✅ | PostgreSQL version (e.g., "16", "15") |
| `instances` | int | ✅ | Number of replicas (1-10) |
| `storage` | object | ✅ | Storage configuration |
| `storage.size` | string | ✅ | e.g., "10Gi", "100Gi" |
| `storage.storageClass` | string | | StorageClass for PVC |
| `resources` | object | | CPU/memory requests and limits |
| `backup` | object | | S3 backup configuration |
| `backup.enabled` | bool | | Enable automated backups |
| `backup.schedule` | string | | Cron schedule (default: "0 2 * * *") |
| `backup.s3Bucket` | string | ✅ | S3 bucket for backups |
| `backup.s3Region` | string | ✅ | AWS region |
| `backup.retentionDays` | int | | Backup retention (default: 30) |
| `monitoring` | object | | Prometheus monitoring config |
| `monitoring.enabled` | bool | | Enable metrics exporter |
| `pgConfig` | map[string]string | | PostgreSQL config overrides |

## Custom Metrics

The operator exposes the following Prometheus metrics on port `:8080`:

| Metric | Type | Description |
|--------|------|-------------|
| `db_operator_postgres_clusters_total` | Gauge | Clusters by phase |
| `db_operator_postgres_cluster_instances` | Gauge | Instances per cluster |
| `db_operator_postgres_cluster_ready_instances` | Gauge | Ready instances per cluster |
| `db_operator_postgres_cluster_storage_bytes` | Gauge | Requested storage per cluster |
| `db_operator_reconcile_duration_seconds` | Histogram | Reconciliation latency |
| `db_operator_reconcile_errors_total` | Counter | Reconciliation error count |

## Monitoring Stack

Deploy Prometheus and Grafana for full observability:

```bash
# Install kube-prometheus-stack
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm install prometheus prometheus-community/kube-prometheus-stack

# Apply alerting rules
kubectl apply -f monitoring/prometheus-rules.yaml

# Import dashboard
# In Grafana: Create → Import → Copy monitoring/grafana-dashboard.json
```

## CI/CD Pipeline

The GitHub Actions workflow (`.github/workflows/ci.yaml`):

1. **Lint** — golangci-lint
2. **Test** — unit tests with coverage
3. **Build** — compile Go binary
4. **Docker** — build and push multi-arch image
5. **Helm Lint** — validate Helm chart
6. **Trivy Scan** — container security scan

## Makefile Targets

```bash
make docker-build    # Build Docker image
make kind-deploy     # Full deploy to kind cluster
make helm-install    # Install via Helm
make sample          # Apply sample CR
make test            # Run tests
```

## Project Structure

```
├── api/v1alpha1/              # CRD type definitions
├── config/
│   ├── crd/                   # CRD YAML manifests
│   ├── manager/               # Operator deployment
│   ├── rbac/                  # RBAC configuration
│   └── samples/               # Sample custom resources
├── controllers/               # Reconciliation logic
├── deploy/argocd/            # ArgoCD application manifests
├── helm/db-operator/         # Helm chart
├── internal/
│   ├── backup/                # S3 backup integration
│   ├── metrics/               # Custom Prometheus metrics
│   └── postgres/              # PostgreSQL management
├── monitoring/                # Prometheus rules + Grafana dashboard
├── .github/workflows/        # CI/CD pipeline
├── Dockerfile                 # Multi-stage build
├── Makefile                   # Automation targets
└── main.go                    # Entrypoint
```

## Roadmap

- [ ] Automated failover with Patroni or pgAutoFailover
- [ ] Connection pooling with PgBouncer
- [ ] Database monitoring via Grafana dashboard
- [ ] Crossplane composition support
- [ ] Backup restore from S3
- [ ] TLS certificate management
- [ ] Horizontal pod autoscaling for read replicas

## Author

**Irfan Ali** — [irfanali.cloud@gmail.com](mailto:irfanali.cloud@gmail.com) — [github.com/irfanjat](https://github.com/irfanjat)

---

*Built with Go, controller-runtime, and lots of ☕*

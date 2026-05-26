package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

var (
	PostgresClusterTotal = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "db_operator_postgres_clusters_total",
			Help: "Total number of PostgresCluster custom resources by phase.",
		},
		[]string{"phase"},
	)

	PostgresClusterInstances = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "db_operator_postgres_cluster_instances",
			Help: "Number of instances per PostgresCluster resource.",
		},
		[]string{"name", "namespace"},
	)

	PostgresClusterReadyInstances = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "db_operator_postgres_cluster_ready_instances",
			Help: "Number of ready instances per PostgresCluster resource.",
		},
		[]string{"name", "namespace"},
	)

	PostgresClusterStorageTotal = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "db_operator_postgres_cluster_storage_bytes",
			Help: "Total requested storage in bytes per PostgresCluster.",
		},
		[]string{"name", "namespace"},
	)

	ReconcileDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "db_operator_reconcile_duration_seconds",
			Help:    "Duration of PostgresCluster reconciliation in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"result"},
	)

	ReconcileErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "db_operator_reconcile_errors_total",
			Help: "Total number of reconciliation errors.",
		},
		[]string{"controller"},
	)
)

func init() {
	metrics.Registry.MustRegister(
		PostgresClusterTotal,
		PostgresClusterInstances,
		PostgresClusterReadyInstances,
		PostgresClusterStorageTotal,
		ReconcileDuration,
		ReconcileErrors,
	)
}

func RecordClusterMetrics(name, namespace, phase string, instances, readyInstances int32, storageBytes float64) {
	PostgresClusterTotal.WithLabelValues(phase).Inc()
	PostgresClusterInstances.WithLabelValues(name, namespace).Set(float64(instances))
	PostgresClusterReadyInstances.WithLabelValues(name, namespace).Set(float64(readyInstances))
	PostgresClusterStorageTotal.WithLabelValues(name, namespace).Set(storageBytes)
}

func ResetClusterMetrics(name, namespace string) {
	PostgresClusterInstances.DeleteLabelValues(name, namespace)
	PostgresClusterReadyInstances.DeleteLabelValues(name, namespace)
	PostgresClusterStorageTotal.DeleteLabelValues(name, namespace)
}

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// PostgresClusterSpec defines the desired state of a PostgresCluster.
type PostgresClusterSpec struct {
	// Version of PostgreSQL to deploy (e.g., "16", "15").
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Pattern=`^\d{2}$`
	Version string `json:"version"`

	// Number of PostgreSQL instances in the cluster.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	Instances int32 `json:"instances"`

	// Storage configuration for PostgreSQL data.
	// +kubebuilder:validation:Required
	Storage PostgresStorage `json:"storage"`

	// Resource requests and limits for the PostgreSQL container.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// Backup configuration for automated backups to S3.
	// +optional
	Backup *BackupConfig `json:"backup,omitempty"`

	// Monitoring configuration for Prometheus metrics exposure.
	// +optional
	Monitoring *MonitoringConfig `json:"monitoring,omitempty"`

	// PostgreSQL configuration parameters (postgresql.conf overrides).
	// +optional
	PGConfig map[string]string `json:"pgConfig,omitempty"`

	// ImagePullSecrets for pulling PostgreSQL images from private registries.
	// +optional
	ImagePullSecrets []string `json:"imagePullSecrets,omitempty"`
}

// PostgresStorage defines storage configuration for PostgreSQL data.
type PostgresStorage struct {
	// Size of the persistent volume (e.g., "10Gi", "100Gi").
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Pattern=`^\d+(Gi|Ti|Mi)$`
	Size string `json:"size"`

	// StorageClass name for dynamic provisioning. Leave empty for cluster default.
	// +optional
	StorageClass string `json:"storageClass,omitempty"`
}

// BackupConfig defines automated backup configuration for S3.
type BackupConfig struct {
	// Enabled enables automated backups to S3.
	Enabled bool `json:"enabled"`

	// Cron schedule for backups (e.g., "0 2 * * *" for daily at 2 AM).
	// +kubebuilder:default:="0 2 * * *"
	// +optional
	Schedule string `json:"schedule,omitempty"`

	// S3 bucket name for storing backups.
	// +kubebuilder:validation:Required
	S3Bucket string `json:"s3Bucket"`

	// S3 region for the backup bucket.
	// +kubebuilder:validation:Required
	S3Region string `json:"s3Region"`

	// Number of days to retain backups.
	// +kubebuilder:default=30
	// +kubebuilder:validation:Minimum=1
	// +optional
	RetentionDays int32 `json:"retentionDays,omitempty"`
}

// MonitoringConfig defines Prometheus monitoring configuration.
type MonitoringConfig struct {
	// Enabled enables the Prometheus exporter sidecar.
	Enabled bool `json:"enabled"`

	// Resource requests/limits for the exporter sidecar.
	// +optional
	ExporterResources corev1.ResourceRequirements `json:"exporterResources,omitempty"`
}

// PostgresClusterStatus defines the observed state of a PostgresCluster.
type PostgresClusterStatus struct {
	// Conditions represent the current service state.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// ReadyInstances is the number of ready PostgreSQL pods.
	ReadyInstances int32 `json:"readyInstances"`

	// Phase is the current lifecycle phase (Pending, Creating, Running, Upgrading, Failed).
	Phase string `json:"phase"`

	// ServiceEndpoint is the DNS name of the primary PostgreSQL service.
	// +optional
	ServiceEndpoint string `json:"serviceEndpoint,omitempty"`

	// BackupLastSuccess is the timestamp of the last successful backup.
	// +optional
	BackupLastSuccess string `json:"backupLastSuccess,omitempty"`

	// ObservedGeneration is the most recent generation observed by the controller.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=pgc
// +kubebuilder:printcolumn:name="Version",type="string",JSONPath=".spec.version",description="PostgreSQL version"
// +kubebuilder:printcolumn:name="Instances",type="integer",JSONPath=".spec.instances",description="Number of instances"
// +kubebuilder:printcolumn:name="Ready",type="integer",JSONPath=".status.readyInstances",description="Ready instances"
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase",description="Current phase"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// PostgresCluster is the Schema for the postgresclusters API.
type PostgresCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   PostgresClusterSpec   `json:"spec,omitempty"`
	Status PostgresClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// PostgresClusterList contains a list of PostgresCluster.
type PostgresClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []PostgresCluster `json:"items"`
}

func init() {
	SchemeBuilder.Register(&PostgresCluster{}, &PostgresClusterList{})
}

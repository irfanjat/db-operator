package controllers

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"time"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	dbv1alpha1 "github.com/irfanjat/db-operator/api/v1alpha1"
)

const (
	pgFinalizer      = "db.irfanali.dev/finalizer"
	defaultPGPort    = 5432
	defaultPGImage   = "postgres"
	exporterImage    = "prometheuscommunity/postgres-exporter:latest"
	defaultBackupImg = "amazon/aws-cli:latest"
)

type PostgresClusterReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Log    logr.Logger
}

func (r *PostgresClusterReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&dbv1alpha1.PostgresCluster{}).
		Owns(&appsv1.StatefulSet{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.Secret{}).
		Owns(&batchv1.CronJob{}).
		Complete(r)
}

func (r *PostgresClusterReconciler) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	log := r.Log.WithValues("postgrescluster", req.NamespacedName)

	pg := &dbv1alpha1.PostgresCluster{}
	if err := r.Get(ctx, req.NamespacedName, pg); err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	if pg.ObjectMeta.DeletionTimestamp.IsZero() {
		if !controllerutil.ContainsFinalizer(pg, pgFinalizer) {
			controllerutil.AddFinalizer(pg, pgFinalizer)
			if err := r.Update(ctx, pg); err != nil {
				return reconcile.Result{}, err
			}
		}
	} else {
		if controllerutil.ContainsFinalizer(pg, pgFinalizer) {
			if err := r.cleanup(ctx, pg); err != nil {
				return reconcile.Result{}, err
			}
			controllerutil.RemoveFinalizer(pg, pgFinalizer)
			if err := r.Update(ctx, pg); err != nil {
				return reconcile.Result{}, err
			}
		}
		return reconcile.Result{}, nil
	}

	if err := r.reconcileSecret(ctx, pg); err != nil {
		log.Error(err, "failed to reconcile secret")
		return reconcile.Result{}, err
	}

	if err := r.reconcileService(ctx, pg); err != nil {
		log.Error(err, "failed to reconcile service")
		return reconcile.Result{}, err
	}

	if err := r.reconcileStatefulSet(ctx, pg); err != nil {
		log.Error(err, "failed to reconcile statefulset")
		return reconcile.Result{}, err
	}

	if pg.Spec.Backup != nil && pg.Spec.Backup.Enabled {
		if err := r.reconcileBackupCronJob(ctx, pg); err != nil {
			log.Error(err, "failed to reconcile backup cronjob")
			return reconcile.Result{}, err
		}
	}

	if err := r.updateStatus(ctx, pg); err != nil {
		log.Error(err, "failed to update status")
		return reconcile.Result{}, err
	}

	return reconcile.Result{RequeueAfter: 30 * time.Second}, nil
}

func (r *PostgresClusterReconciler) reconcileSecret(ctx context.Context, pg *dbv1alpha1.PostgresCluster) error {
	secret := &corev1.Secret{}
	secretName := fmt.Sprintf("%s-credentials", pg.Name)

	if err := r.Get(ctx, types.NamespacedName{Name: secretName, Namespace: pg.Namespace}, secret); err == nil {
		return nil
	}

	password, err := generatePassword(24)
	if err != nil {
		return fmt.Errorf("generate database password: %w", err)
	}

	secret = &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretName,
			Namespace: pg.Namespace,
			Labels:    labelsForPostgres(pg),
		},
		StringData: map[string]string{
			"postgres-user":     "pgadmin",
			"postgres-password": password,
			"postgres-database": "appdb",
		},
	}
	if err := controllerutil.SetControllerReference(pg, secret, r.Scheme); err != nil {
		return fmt.Errorf("set secret owner reference: %w", err)
	}
	return r.Create(ctx, secret)
}

func (r *PostgresClusterReconciler) reconcileService(ctx context.Context, pg *dbv1alpha1.PostgresCluster) error {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pg.Name,
			Namespace: pg.Namespace,
			Labels:    labelsForPostgres(pg),
		},
		Spec: corev1.ServiceSpec{
			Ports: []corev1.ServicePort{{
				Name:       "postgres",
				Port:       defaultPGPort,
				TargetPort: intstr.FromInt(defaultPGPort),
				Protocol:   corev1.ProtocolTCP,
			}},
			Selector:  labelsForPostgres(pg),
			Type:      corev1.ServiceTypeClusterIP,
			ClusterIP: "",
		},
	}
	if err := controllerutil.SetControllerReference(pg, svc, r.Scheme); err != nil {
		return fmt.Errorf("set service owner reference: %w", err)
	}

	existing := &corev1.Service{}
	if err := r.Get(ctx, types.NamespacedName{Name: pg.Name, Namespace: pg.Namespace}, existing); err != nil {
		if apierrors.IsNotFound(err) {
			return r.Create(ctx, svc)
		}
		return err
	}
	existing.Spec.Ports = svc.Spec.Ports
	existing.Spec.Selector = svc.Spec.Selector
	return r.Update(ctx, existing)
}

func (r *PostgresClusterReconciler) reconcileStatefulSet(ctx context.Context, pg *dbv1alpha1.PostgresCluster) error {
	replicas := pg.Spec.Instances
	storageSize := pg.Spec.Storage.Size

	podLabels := labelsForPostgres(pg)

	containers := []corev1.Container{{
		Name:  "postgres",
		Image: fmt.Sprintf("%s:%s", defaultPGImage, pg.Spec.Version),
		Ports: []corev1.ContainerPort{{ContainerPort: defaultPGPort, Name: "postgres"}},
		EnvFrom: []corev1.EnvFromSource{{
			SecretRef: &corev1.SecretEnvSource{
				LocalObjectReference: corev1.LocalObjectReference{
					Name: fmt.Sprintf("%s-credentials", pg.Name),
				},
			},
		}},
		Env: []corev1.EnvVar{
			{Name: "POSTGRES_USER", ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: fmt.Sprintf("%s-credentials", pg.Name)},
					Key:                  "postgres-user",
				},
			}},
			{Name: "POSTGRES_PASSWORD", ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: fmt.Sprintf("%s-credentials", pg.Name)},
					Key:                  "postgres-password",
				},
			}},
			{Name: "POSTGRES_DB", ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: fmt.Sprintf("%s-credentials", pg.Name)},
					Key:                  "postgres-database",
				},
			}},
			{Name: "PGDATA", Value: "/var/lib/postgresql/data/pgdata"},
		},
		Resources: pg.Spec.Resources,
		LivenessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				Exec: &corev1.ExecAction{Command: []string{"pg_isready", "-U", "pgadmin"}},
			},
			InitialDelaySeconds: 30,
			PeriodSeconds:       10,
		},
		ReadinessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				Exec: &corev1.ExecAction{Command: []string{"pg_isready", "-U", "pgadmin"}},
			},
			InitialDelaySeconds: 5,
			PeriodSeconds:       5,
		},
		VolumeMounts: []corev1.VolumeMount{{
			Name:      "data",
			MountPath: "/var/lib/postgresql/data",
		}},
	}}

	if pg.Spec.Monitoring != nil && pg.Spec.Monitoring.Enabled {
		containers = append(containers, corev1.Container{
			Name:  "exporter",
			Image: exporterImage,
			Ports: []corev1.ContainerPort{{ContainerPort: 9187, Name: "metrics"}},
			Env: []corev1.EnvVar{
				{Name: "DATA_SOURCE_NAME", Value: fmt.Sprintf(
					"postgresql://pgadmin:$(POSTGRES_PASSWORD)@localhost:%d/appdb?sslmode=disable",
					defaultPGPort,
				)},
			},
			EnvFrom: []corev1.EnvFromSource{{
				SecretRef: &corev1.SecretEnvSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: fmt.Sprintf("%s-credentials", pg.Name),
					},
				},
			}},
			Resources: pg.Spec.Monitoring.ExporterResources,
		})
	}

	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pg.Name,
			Namespace: pg.Namespace,
			Labels:    podLabels,
		},
		Spec: appsv1.StatefulSetSpec{
			Replicas:    &replicas,
			Selector:    &metav1.LabelSelector{MatchLabels: podLabels},
			ServiceName: pg.Name,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: podLabels},
				Spec: corev1.PodSpec{
					Containers: containers,
					Volumes: []corev1.Volume{{
						Name: "data",
						VolumeSource: corev1.VolumeSource{
							PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
								ClaimName: "data",
							},
						},
					}},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{{
				ObjectMeta: metav1.ObjectMeta{Name: "data"},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: resource.MustParse(storageSize),
						},
					},
					StorageClassName: storageClassPtr(pg.Spec.Storage.StorageClass),
				},
			}},
		},
	}
	if err := controllerutil.SetControllerReference(pg, sts, r.Scheme); err != nil {
		return fmt.Errorf("set statefulset owner reference: %w", err)
	}

	existing := &appsv1.StatefulSet{}
	if err := r.Get(ctx, types.NamespacedName{Name: pg.Name, Namespace: pg.Namespace}, existing); err != nil {
		if apierrors.IsNotFound(err) {
			return r.Create(ctx, sts)
		}
		return err
	}
	existing.Spec.Replicas = sts.Spec.Replicas
	existing.Spec.Template = sts.Spec.Template
	return r.Update(ctx, existing)
}

func (r *PostgresClusterReconciler) reconcileBackupCronJob(ctx context.Context, pg *dbv1alpha1.PostgresCluster) error {
	backup := pg.Spec.Backup
	schedule := backup.Schedule
	if schedule == "" {
		schedule = "0 2 * * *"
	}

	cj := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-backup", pg.Name),
			Namespace: pg.Namespace,
			Labels:    labelsForPostgres(pg),
		},
		Spec: batchv1.CronJobSpec{
			Schedule: schedule,
			JobTemplate: batchv1.JobTemplateSpec{
				Spec: batchv1.JobSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							RestartPolicy: corev1.RestartPolicyOnFailure,
							Containers: []corev1.Container{{
								Name:    "pg-backup",
								Image:   defaultBackupImg,
								Command: []string{"/bin/sh", "-c"},
								Args: []string{fmt.Sprintf(
									`PGPASSWORD="$POSTGRES_PASSWORD" pg_dump -h %s -U pgadmin appdb | aws s3 cp - s3://%s/backups/$(date +%%Y-%%m-%%d-%%H%%M%%S).sql`,
									pg.Name, backup.S3Bucket,
								)},
								Env: []corev1.EnvVar{
									{Name: "AWS_REGION", Value: backup.S3Region},
									{Name: "POSTGRES_PASSWORD", ValueFrom: &corev1.EnvVarSource{
										SecretKeyRef: &corev1.SecretKeySelector{
											LocalObjectReference: corev1.LocalObjectReference{Name: fmt.Sprintf("%s-credentials", pg.Name)},
											Key:                  "postgres-password",
										},
									}},
								},
							}},
						},
					},
				},
			},
		},
	}
	if err := controllerutil.SetControllerReference(pg, cj, r.Scheme); err != nil {
		return fmt.Errorf("set backup cronjob owner reference: %w", err)
	}

	existing := &batchv1.CronJob{}
	if err := r.Get(ctx, types.NamespacedName{Name: cj.Name, Namespace: pg.Namespace}, existing); err != nil {
		if apierrors.IsNotFound(err) {
			return r.Create(ctx, cj)
		}
		return err
	}
	existing.Spec = cj.Spec
	return r.Update(ctx, existing)
}

func (r *PostgresClusterReconciler) updateStatus(ctx context.Context, pg *dbv1alpha1.PostgresCluster) error {
	sts := &appsv1.StatefulSet{}
	if err := r.Get(ctx, types.NamespacedName{Name: pg.Name, Namespace: pg.Namespace}, sts); err != nil {
		return client.IgnoreNotFound(err)
	}

	pg.Status.ReadyInstances = sts.Status.ReadyReplicas
	pg.Status.ServiceEndpoint = fmt.Sprintf("%s.%s.svc.cluster.local:%d", pg.Name, pg.Namespace, defaultPGPort)

	switch {
	case sts.Status.ReadyReplicas == pg.Spec.Instances:
		pg.Status.Phase = "Running"
	case sts.Status.ReadyReplicas > 0:
		pg.Status.Phase = "Progressing"
	default:
		pg.Status.Phase = "Pending"
	}
	pg.Status.ObservedGeneration = pg.Generation

	return r.Status().Update(ctx, pg)
}

func (r *PostgresClusterReconciler) cleanup(ctx context.Context, pg *dbv1alpha1.PostgresCluster) error {
	log := r.Log.WithValues("postgrescluster", pg.Name)
	log.Info("performing finalizer cleanup")

	propagation := metav1.DeletePropagationForeground
	deleteOpts := &client.DeleteOptions{PropagationPolicy: &propagation}

	if err := r.Delete(ctx, &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: pg.Name, Namespace: pg.Namespace}}, deleteOpts); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete statefulset: %w", err)
	}
	if err := r.Delete(ctx, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: pg.Name, Namespace: pg.Namespace}}, deleteOpts); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete service: %w", err)
	}
	if err := r.Delete(ctx, &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-backup", pg.Name), Namespace: pg.Namespace}}, deleteOpts); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete backup cronjob: %w", err)
	}

	return nil
}

func labelsForPostgres(pg *dbv1alpha1.PostgresCluster) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "postgresql",
		"app.kubernetes.io/instance":   pg.Name,
		"app.kubernetes.io/component":  "database",
		"app.kubernetes.io/managed-by": "db-operator",
	}
}

func storageClassPtr(sc string) *string {
	if sc == "" {
		return nil
	}
	return &sc
}

func generatePassword(length int) (string, error) {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
	b := make([]byte, length)
	maxIndex := big.NewInt(int64(len(chars)))
	for i := range b {
		n, err := rand.Int(rand.Reader, maxIndex)
		if err != nil {
			return "", err
		}
		b[i] = chars[n.Int64()]
	}
	return string(b), nil
}

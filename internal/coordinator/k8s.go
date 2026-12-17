package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	shardsConfigMapSuffix = "-shards"
	shardsDataKey         = "shards.json"
	shardsMountPath       = "/config"
	captureVolumeName     = "captures"
	shardsVolumeName      = "shards"
	jobTTLSeconds         = int32(600)
)

// K8sOrchestrator is a client-go backed JobOrchestrator. It creates a batch/v1
// Job per run plus a ConfigMap holding that run's shard plan.
type K8sOrchestrator struct {
	Client kubernetes.Interface
}

// NewK8sOrchestrator returns an orchestrator using client for all cluster
// operations.
func NewK8sOrchestrator(client kubernetes.Interface) *K8sOrchestrator {
	return &K8sOrchestrator{Client: client}
}

// Create ensures the run's shards ConfigMap and worker Job exist. It is
// idempotent: an existing ConfigMap is updated and an existing Job is reported
// as already created without error.
func (k *K8sOrchestrator) Create(ctx context.Context, spec WorkerJobSpec) (string, error) {
	if err := k.ensureConfigMap(ctx, spec); err != nil {
		return "", err
	}

	job := k.buildJob(spec)
	if _, err := k.Client.BatchV1().Jobs(spec.Namespace).Create(ctx, job, metav1.CreateOptions{}); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return job.Name, nil
		}
		return "", fmt.Errorf("create job %s/%s: %w", spec.Namespace, job.Name, err)
	}
	return job.Name, nil
}

// Delete removes the run's Job and shards ConfigMap, ignoring objects that are
// already gone.
func (k *K8sOrchestrator) Delete(ctx context.Context, namespace, name string) error {
	if err := k.Client.BatchV1().Jobs(namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete job %s/%s: %w", namespace, name, err)
	}
	cmName := name + shardsConfigMapSuffix
	if err := k.Client.CoreV1().ConfigMaps(namespace).Delete(ctx, cmName, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete configmap %s/%s: %w", namespace, cmName, err)
	}
	return nil
}

func (k *K8sOrchestrator) ensureConfigMap(ctx context.Context, spec WorkerJobSpec) error {
	configMaps := k.Client.CoreV1().ConfigMaps(spec.Namespace)
	desired := k.buildConfigMap(spec)

	if _, err := configMaps.Create(ctx, desired, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create configmap %s/%s: %w", spec.Namespace, desired.Name, err)
		}
		existing, getErr := configMaps.Get(ctx, desired.Name, metav1.GetOptions{})
		if getErr != nil {
			return fmt.Errorf("get configmap %s/%s: %w", spec.Namespace, desired.Name, getErr)
		}
		desired.ResourceVersion = existing.ResourceVersion
		if _, updateErr := configMaps.Update(ctx, desired, metav1.UpdateOptions{}); updateErr != nil {
			return fmt.Errorf("update configmap %s/%s: %w", spec.Namespace, desired.Name, updateErr)
		}
	}
	return nil
}

// buildJob renders the batch/v1 Job for spec. It is pure so it can be unit
// tested without a cluster.
func (k *K8sOrchestrator) buildJob(spec WorkerJobSpec) *batchv1.Job {
	labels := map[string]string{
		"app":    "loadtest",
		"run-id": spec.RunID,
	}

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: spec.Namespace,
			Labels:    labels,
		},
		Spec: batchv1.JobSpec{
			Parallelism:             &spec.Parallelism,
			Completions:             &spec.Completions,
			BackoffLimit:            &spec.BackoffLimit,
			TTLSecondsAfterFinished: int32Ptr(jobTTLSeconds),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:  "worker",
							Image: spec.WorkerImage,
							Env:   workerEnv(spec.Env),
							VolumeMounts: []corev1.VolumeMount{
								{Name: captureVolumeName, MountPath: spec.CaptureDir},
								{Name: shardsVolumeName, MountPath: shardsMountPath},
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("100m"),
									corev1.ResourceMemory: resource.MustParse("128Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("500m"),
									corev1.ResourceMemory: resource.MustParse("512Mi"),
								},
							},
						},
						{
							Name:    "capture",
							Image:   spec.CaptureImage,
							Command: []string{"/capture.sh"},
							Env: []corev1.EnvVar{
								{Name: "ENDPOINTS", Value: strings.Join(spec.Endpoints, ",")},
								{Name: "CAPTURE_DIR", Value: spec.CaptureDir},
								{Name: "ROTATE_MB", Value: "100"},
							},
							SecurityContext: &corev1.SecurityContext{
								Capabilities: &corev1.Capabilities{
									Add: []corev1.Capability{"NET_RAW"},
								},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: captureVolumeName, MountPath: spec.CaptureDir},
							},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("100m"),
									corev1.ResourceMemory: resource.MustParse("256Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("500m"),
									corev1.ResourceMemory: resource.MustParse("1Gi"),
								},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: captureVolumeName,
							VolumeSource: corev1.VolumeSource{
								PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
									ClaimName: spec.PVCName,
								},
							},
						},
						{
							Name: shardsVolumeName,
							VolumeSource: corev1.VolumeSource{
								ConfigMap: &corev1.ConfigMapVolumeSource{
									LocalObjectReference: corev1.LocalObjectReference{
										Name: spec.Name + shardsConfigMapSuffix,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// buildConfigMap renders the ConfigMap containing spec.Shards as JSON under the
// shards.json key.
func (k *K8sOrchestrator) buildConfigMap(spec WorkerJobSpec) *corev1.ConfigMap {
	// model.Shard is a plain struct of primitives, so Marshal cannot fail.
	data, _ := json.Marshal(spec.Shards)
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name + shardsConfigMapSuffix,
			Namespace: spec.Namespace,
			Labels: map[string]string{
				"app":    "loadtest",
				"run-id": spec.RunID,
			},
		},
		Data: map[string]string{
			shardsDataKey: string(data),
		},
	}
}

// workerEnv renders spec.Env in sorted key order, then appends the Downward API
// supplied completion index used by the worker to pick its shard.
func workerEnv(env map[string]string) []corev1.EnvVar {
	keys := make([]string, 0, len(env))
	for name := range env {
		keys = append(keys, name)
	}
	sort.Strings(keys)

	out := make([]corev1.EnvVar, 0, len(keys)+1)
	for _, name := range keys {
		out = append(out, corev1.EnvVar{Name: name, Value: env[name]})
	}
	out = append(out, corev1.EnvVar{
		Name: "JOB_COMPLETION_INDEX",
		ValueFrom: &corev1.EnvVarSource{
			FieldRef: &corev1.ObjectFieldSelector{
				FieldPath: "metadata.annotations['batch.kubernetes.io/job-completion-index']",
			},
		},
	})
	return out
}

func int32Ptr(v int32) *int32 { return &v }

var _ JobOrchestrator = (*K8sOrchestrator)(nil)

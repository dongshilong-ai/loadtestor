package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"
)

const (
	shardsConfigMapSuffix = "-shards"
	shardsDataKey         = "shards.json"
	captureVolumeName     = "captures"
	runtimeVolumeName     = "runtime"
	captureScriptVolume   = "capture-script"
	lmeKeyVolume          = "lme-key"
	runtimeMountPath      = "/run/loadtest"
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
	created, err := k.Client.BatchV1().Jobs(spec.Namespace).Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		if apierrors.IsAlreadyExists(err) {
			return job.Name, nil
		}
		return "", fmt.Errorf("create job %s/%s: %w", spec.Namespace, job.Name, err)
	}
	k.attachConfigMapOwner(ctx, spec, created)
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
	desired, err := k.buildConfigMap(spec)
	if err != nil {
		return fmt.Errorf("build configmap %s/%s: %w", spec.Namespace, spec.Name+shardsConfigMapSuffix, err)
	}

	if _, err := configMaps.Create(ctx, desired, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create configmap %s/%s: %w", spec.Namespace, desired.Name, err)
		}
		existing, getErr := configMaps.Get(ctx, desired.Name, metav1.GetOptions{})
		if getErr != nil {
			return fmt.Errorf("get configmap %s/%s: %w", spec.Namespace, desired.Name, getErr)
		}
		desired.ResourceVersion = existing.ResourceVersion
		desired.OwnerReferences = existing.OwnerReferences
		if _, updateErr := configMaps.Update(ctx, desired, metav1.UpdateOptions{}); updateErr != nil {
			return fmt.Errorf("update configmap %s/%s: %w", spec.Namespace, desired.Name, updateErr)
		}
	}
	return nil
}

// attachConfigMapOwner best-effort points the shards ConfigMap at the created
// Job so TTL garbage collection removes both together. Failures are ignored:
// the Job and ConfigMap are already usable without the reference.
func (k *K8sOrchestrator) attachConfigMapOwner(ctx context.Context, spec WorkerJobSpec, job *batchv1.Job) {
	configMaps := k.Client.CoreV1().ConfigMaps(spec.Namespace)
	name := spec.Name + shardsConfigMapSuffix
	cm, err := configMaps.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return
	}
	cm.OwnerReferences = []metav1.OwnerReference{
		{
			APIVersion: "batch/v1",
			Kind:       "Job",
			Name:       job.Name,
			UID:        job.UID,
		},
	}
	_, _ = configMaps.Update(ctx, cm, metav1.UpdateOptions{})
}

// buildJob renders the batch/v1 Job for spec. It is pure so it can be unit
// tested without a cluster.
func (k *K8sOrchestrator) buildJob(spec WorkerJobSpec) *batchv1.Job {
	labels := map[string]string{
		"app":    "loadtest",
		"run-id": sanitizeLabelValue(spec.RunID),
	}

	captureCommand := []string{"/capture.sh"}
	workerMounts := []corev1.VolumeMount{
		{Name: captureVolumeName, MountPath: spec.CaptureDir},
		{Name: runtimeVolumeName, MountPath: runtimeMountPath},
	}
	captureMounts := []corev1.VolumeMount{
		{Name: captureVolumeName, MountPath: spec.CaptureDir},
		{Name: runtimeVolumeName, MountPath: runtimeMountPath},
	}
	volumes := []corev1.Volume{
		{
			Name: captureVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: spec.PVCName,
				},
			},
		},
		{
			Name: runtimeVolumeName,
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
	}
	if spec.LMEKeySecret != "" {
		key := spec.LMEKeySecretKey
		if key == "" {
			key = "public.pem"
		}
		workerMounts = append(workerMounts, corev1.VolumeMount{
			Name:      lmeKeyVolume,
			MountPath: "/etc/lme",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: lmeKeyVolume,
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: spec.LMEKeySecret,
					Items:      []corev1.KeyToPath{{Key: key, Path: key}},
				},
			},
		})
	}
	if spec.CaptureScriptConfigMap != "" {
		captureCommand = []string{"/scripts/capture.sh"}
		captureMounts = append(captureMounts, corev1.VolumeMount{
			Name:      captureScriptVolume,
			MountPath: "/scripts",
			ReadOnly:  true,
		})
		volumes = append(volumes, corev1.Volume{
			Name: captureScriptVolume,
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: spec.CaptureScriptConfigMap},
					DefaultMode:          ptr.To(int32(0o555)),
				},
			},
		})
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
			CompletionMode:          ptr.To(batchv1.IndexedCompletion),
			BackoffLimit:            &spec.BackoffLimit,
			TTLSecondsAfterFinished: int32Ptr(jobTTLSeconds),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "worker",
							Image:   spec.WorkerImage,
							Command: []string{"/worker"},
							Env: append(workerEnv(spec.Env), corev1.EnvVar{
								Name: "POD_NAME",
								ValueFrom: &corev1.EnvVarSource{
									FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"},
								},
							}),
							VolumeMounts: workerMounts,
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
							Command: captureCommand,
							Env: []corev1.EnvVar{
								{Name: "CAPTURE_DIR", Value: spec.CaptureDir},
								{Name: "ROTATE_MB", Value: "100"},
								{Name: "CAPTURE_ENDPOINT_FILE", Value: runtimeMountPath + "/endpoint"},
								{Name: "CAPTURE_READY_FILE", Value: runtimeMountPath + "/capture-ready"},
							},
							SecurityContext: &corev1.SecurityContext{
								Capabilities: &corev1.Capabilities{
									Add: []corev1.Capability{"NET_RAW"},
								},
							},
							VolumeMounts: captureMounts,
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
					Volumes: volumes,
				},
			},
		},
	}
}

// buildConfigMap renders the ConfigMap containing spec.Shards as JSON under the
// shards.json key.
func (k *K8sOrchestrator) buildConfigMap(spec WorkerJobSpec) (*corev1.ConfigMap, error) {
	data, err := json.Marshal(spec.Shards)
	if err != nil {
		return nil, fmt.Errorf("marshal shards: %w", err)
	}
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name + shardsConfigMapSuffix,
			Namespace: spec.Namespace,
			Labels: map[string]string{
				"app":    "loadtest",
				"run-id": sanitizeLabelValue(spec.RunID),
			},
		},
		Data: map[string]string{
			shardsDataKey: string(data),
		},
	}, nil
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
	if _, ok := env["JOB_COMPLETION_INDEX"]; !ok {
		out = append(out, corev1.EnvVar{
			Name: "JOB_COMPLETION_INDEX",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{
					FieldPath: "metadata.annotations['batch.kubernetes.io/job-completion-index']",
				},
			},
		})
	}
	return out
}

func int32Ptr(v int32) *int32 { return &v }

var _ JobOrchestrator = (*K8sOrchestrator)(nil)

package coordinator

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"sort"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"example.com/loadtest/internal/model"
)

func testWorkerSpec() WorkerJobSpec {
	return WorkerJobSpec{
		Name:         "run-abc",
		Namespace:    "loadtest",
		Parallelism:  2,
		Completions:  2,
		WorkerImage:  "registry/worker:test",
		CaptureImage: "registry/capture:test",
		PVCName:      "captures-pvc",
		CaptureDir:   "/captures",
		Shards: []model.Shard{
			{RunID: "abc", ID: 0, StartIndex: 0, Count: 5, Rate: 1.5, Seed: 9},
			{RunID: "abc", ID: 1, StartIndex: 5, Count: 5, Rate: 1.5, Seed: 10},
		},
		RunID:        "abc",
		APIBaseURL:   "http://loadtest-api:8080",
		BackoffLimit: 3,
		Env: map[string]string{
			"RUN_ID":       "abc",
			"API_BASE_URL": "http://loadtest-api:8080",
			"ZED":          "last",
			"ALPHA":        "first",
		},
	}
}

func findContainer(t *testing.T, containers []corev1.Container, name string) corev1.Container {
	t.Helper()
	for _, c := range containers {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("container %q not found", name)
	return corev1.Container{}
}

func findEnv(t *testing.T, env []corev1.EnvVar, name string) corev1.EnvVar {
	t.Helper()
	for _, e := range env {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("env %q not found", name)
	return corev1.EnvVar{}
}

func findMount(t *testing.T, mounts []corev1.VolumeMount, name string) corev1.VolumeMount {
	t.Helper()
	for _, m := range mounts {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("volume mount %q not found", name)
	return corev1.VolumeMount{}
}

func findVolume(t *testing.T, volumes []corev1.Volume, name string) corev1.Volume {
	t.Helper()
	for _, v := range volumes {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("volume %q not found", name)
	return corev1.Volume{}
}

func TestBuildJob(t *testing.T) {
	spec := testWorkerSpec()
	k := NewK8sOrchestrator(fake.NewClientset())

	job := k.buildJob(spec)

	if job.Name != spec.Name {
		t.Errorf("job name = %q, want %q", job.Name, spec.Name)
	}
	if job.Namespace != spec.Namespace {
		t.Errorf("job namespace = %q, want %q", job.Namespace, spec.Namespace)
	}
	if job.Labels["app"] != "loadtest" {
		t.Errorf("job label app = %q, want loadtest", job.Labels["app"])
	}
	if job.Labels["run-id"] != spec.RunID {
		t.Errorf("job label run-id = %q, want %q", job.Labels["run-id"], spec.RunID)
	}

	if job.Spec.Parallelism == nil || *job.Spec.Parallelism != spec.Parallelism {
		t.Errorf("parallelism = %v, want %d", job.Spec.Parallelism, spec.Parallelism)
	}
	if job.Spec.Completions == nil || *job.Spec.Completions != spec.Completions {
		t.Errorf("completions = %v, want %d", job.Spec.Completions, spec.Completions)
	}
	if job.Spec.BackoffLimit == nil || *job.Spec.BackoffLimit != spec.BackoffLimit {
		t.Errorf("backoff limit = %v, want %d", job.Spec.BackoffLimit, spec.BackoffLimit)
	}
	if job.Spec.CompletionMode == nil || *job.Spec.CompletionMode != batchv1.IndexedCompletion {
		t.Errorf("completion mode = %v, want Indexed", job.Spec.CompletionMode)
	}
	if job.Spec.TTLSecondsAfterFinished == nil || *job.Spec.TTLSecondsAfterFinished != 600 {
		t.Errorf("ttl seconds after finished = %v, want 600", job.Spec.TTLSecondsAfterFinished)
	}

	pod := job.Spec.Template
	if pod.Labels["app"] != "loadtest" {
		t.Errorf("pod label app = %q, want loadtest", pod.Labels["app"])
	}
	if pod.Labels["run-id"] != spec.RunID {
		t.Errorf("pod label run-id = %q, want %q", pod.Labels["run-id"], spec.RunID)
	}
	if pod.Spec.RestartPolicy != corev1.RestartPolicyNever {
		t.Errorf("restart policy = %q, want Never", pod.Spec.RestartPolicy)
	}
	if len(pod.Spec.Containers) != 2 {
		t.Fatalf("containers = %d, want 2", len(pod.Spec.Containers))
	}

	worker := findContainer(t, pod.Spec.Containers, "worker")
	if worker.Image != spec.WorkerImage {
		t.Errorf("worker image = %q, want %q", worker.Image, spec.WorkerImage)
	}
	if len(worker.Command) != 1 || worker.Command[0] != "/worker" {
		t.Errorf("worker command = %v, want [/worker]", worker.Command)
	}
	for name, want := range spec.Env {
		if got := findEnv(t, worker.Env, name).Value; got != want {
			t.Errorf("worker env %s = %q, want %q", name, got, want)
		}
	}
	indexVar := findEnv(t, worker.Env, "JOB_COMPLETION_INDEX")
	if indexVar.ValueFrom == nil || indexVar.ValueFrom.FieldRef == nil {
		t.Fatalf("JOB_COMPLETION_INDEX missing fieldRef: %#v", indexVar)
	}
	wantFieldPath := "metadata.annotations['batch.kubernetes.io/job-completion-index']"
	if indexVar.ValueFrom.FieldRef.FieldPath != wantFieldPath {
		t.Errorf("JOB_COMPLETION_INDEX fieldPath = %q, want %q", indexVar.ValueFrom.FieldRef.FieldPath, wantFieldPath)
	}

	var envNames []string
	for _, e := range worker.Env {
		if e.Name == "JOB_COMPLETION_INDEX" || e.Name == "POD_NAME" {
			continue
		}
		envNames = append(envNames, e.Name)
	}
	if !sort.StringsAreSorted(envNames) {
		t.Errorf("worker env names not sorted: %v", envNames)
	}

	if got := findMount(t, worker.VolumeMounts, "captures"); got.MountPath != spec.CaptureDir {
		t.Errorf("worker captures mount = %q, want %q", got.MountPath, spec.CaptureDir)
	}
	if got := findMount(t, worker.VolumeMounts, "runtime"); got.MountPath != "/run/loadtest" {
		t.Errorf("worker runtime mount = %q, want /run/loadtest", got.MountPath)
	}

	capture := findContainer(t, pod.Spec.Containers, "capture")
	if capture.Image != spec.CaptureImage {
		t.Errorf("capture image = %q, want %q", capture.Image, spec.CaptureImage)
	}
	if len(capture.Command) != 1 || capture.Command[0] != "/capture.sh" {
		t.Errorf("capture command = %v, want [/capture.sh]", capture.Command)
	}
	if got := findEnv(t, capture.Env, "CAPTURE_DIR").Value; got != spec.CaptureDir {
		t.Errorf("capture CAPTURE_DIR = %q, want %q", got, spec.CaptureDir)
	}
	if got := findEnv(t, capture.Env, "ROTATE_MB").Value; got != "100" {
		t.Errorf("capture ROTATE_MB = %q, want 100", got)
	}
	if got := findEnv(t, capture.Env, "CAPTURE_ENDPOINT_FILE").Value; got != "/run/loadtest/endpoint" {
		t.Errorf("capture CAPTURE_ENDPOINT_FILE = %q", got)
	}
	if got := findEnv(t, capture.Env, "CAPTURE_READY_FILE").Value; got != "/run/loadtest/capture-ready" {
		t.Errorf("capture CAPTURE_READY_FILE = %q", got)
	}
	for _, banned := range []string{"ENDPOINTS"} {
		for _, e := range capture.Env {
			if e.Name == banned {
				t.Errorf("capture must not receive %s", banned)
			}
		}
	}
	if capture.SecurityContext == nil || capture.SecurityContext.Capabilities == nil {
		t.Fatalf("capture security context missing capabilities")
	}
	if !hasCapability(capture.SecurityContext.Capabilities.Add, "NET_RAW") {
		t.Errorf("capture capabilities = %v, want NET_RAW", capture.SecurityContext.Capabilities.Add)
	}
	if got := findMount(t, capture.VolumeMounts, "captures"); got.MountPath != spec.CaptureDir {
		t.Errorf("capture captures mount = %q, want %q", got.MountPath, spec.CaptureDir)
	}
	if got := findMount(t, capture.VolumeMounts, "runtime"); got.MountPath != "/run/loadtest" {
		t.Errorf("capture runtime mount = %q, want /run/loadtest", got.MountPath)
	}

	pvc := findVolume(t, pod.Spec.Volumes, "captures")
	if pvc.PersistentVolumeClaim == nil || pvc.PersistentVolumeClaim.ClaimName != spec.PVCName {
		t.Errorf("captures volume claim = %#v, want %q", pvc.PersistentVolumeClaim, spec.PVCName)
	}
	runtimeVol := findVolume(t, pod.Spec.Volumes, "runtime")
	if runtimeVol.EmptyDir == nil {
		t.Errorf("runtime volume = %#v, want emptyDir", runtimeVol.VolumeSource)
	}
}

func TestBuildJobDoesNotDuplicateCompletionIndex(t *testing.T) {
	spec := testWorkerSpec()
	spec.Env = map[string]string{
		"JOB_COMPLETION_INDEX": "7",
		"ALPHA":                "first",
	}
	k := NewK8sOrchestrator(fake.NewClientset())

	job := k.buildJob(spec)
	worker := findContainer(t, job.Spec.Template.Spec.Containers, "worker")

	var found []corev1.EnvVar
	for _, e := range worker.Env {
		if e.Name == "JOB_COMPLETION_INDEX" {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("JOB_COMPLETION_INDEX entries = %d, want 1: %#v", len(found), worker.Env)
	}
	if found[0].Value != "7" {
		t.Errorf("JOB_COMPLETION_INDEX value = %q, want 7", found[0].Value)
	}
	if found[0].ValueFrom != nil {
		t.Errorf("JOB_COMPLETION_INDEX unexpectedly has valueFrom: %#v", found[0].ValueFrom)
	}
}

func TestBuildJobSanitizesRunIDLabel(t *testing.T) {
	spec := testWorkerSpec()
	spec.RunID = "Run_ABC/123 And.A-Very-Long-Identifier-That-Exceeds-The-Sixty-Three-Character-Limit"
	k := NewK8sOrchestrator(fake.NewClientset())

	job := k.buildJob(spec)
	label := job.Labels["run-id"]
	if len(label) > 63 {
		t.Errorf("run-id label length = %d, want <=63: %q", len(label), label)
	}
	valid := regexp.MustCompile(`^[a-z0-9-]+$`)
	if !valid.MatchString(label) {
		t.Errorf("run-id label %q contains invalid characters", label)
	}
	if label != job.Spec.Template.Labels["run-id"] {
		t.Errorf("job/pod run-id labels differ: %q / %q", label, job.Spec.Template.Labels["run-id"])
	}
}

func hasCapability(caps []corev1.Capability, want corev1.Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func TestBuildConfigMap(t *testing.T) {
	spec := testWorkerSpec()
	k := NewK8sOrchestrator(fake.NewClientset())

	cm, err := k.buildConfigMap(spec)
	if err != nil {
		t.Fatalf("buildConfigMap error: %v", err)
	}

	if cm.Name != spec.Name+"-shards" {
		t.Errorf("configmap name = %q, want %q", cm.Name, spec.Name+"-shards")
	}
	if cm.Namespace != spec.Namespace {
		t.Errorf("configmap namespace = %q, want %q", cm.Namespace, spec.Namespace)
	}
	raw, ok := cm.Data["shards.json"]
	if !ok {
		t.Fatalf("configmap missing shards.json: %#v", cm.Data)
	}
	var got []model.Shard
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("shards.json is not valid JSON: %v", err)
	}
	if !reflect.DeepEqual(got, spec.Shards) {
		t.Errorf("shards = %#v, want %#v", got, spec.Shards)
	}
}

func TestCreateCreatesConfigMapAndJob(t *testing.T) {
	spec := testWorkerSpec()
	client := fake.NewClientset()
	k := NewK8sOrchestrator(client)

	name, err := k.Create(context.Background(), spec)
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if name != spec.Name {
		t.Errorf("name = %q, want %q", name, spec.Name)
	}

	cm, err := client.CoreV1().ConfigMaps(spec.Namespace).Get(context.Background(), spec.Name+"-shards", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get configmap: %v", err)
	}
	var shards []model.Shard
	if err := json.Unmarshal([]byte(cm.Data["shards.json"]), &shards); err != nil {
		t.Fatalf("shards.json is not valid JSON: %v", err)
	}
	if len(shards) != len(spec.Shards) {
		t.Errorf("shards length = %d, want %d", len(shards), len(spec.Shards))
	}

	job, err := client.BatchV1().Jobs(spec.Namespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if job.Name != spec.Name {
		t.Errorf("job name = %q, want %q", job.Name, spec.Name)
	}

	if len(cm.OwnerReferences) != 1 {
		t.Fatalf("configmap owner references = %d, want 1: %#v", len(cm.OwnerReferences), cm.OwnerReferences)
	}
	ref := cm.OwnerReferences[0]
	if ref.APIVersion != "batch/v1" || ref.Kind != "Job" || ref.Name != job.Name {
		t.Errorf("configmap owner reference = %#v, want batch/v1 Job %q", ref, job.Name)
	}
	if job.UID != "" && ref.UID != job.UID {
		t.Errorf("configmap owner UID = %q, want job UID %q", ref.UID, job.UID)
	}
}

func TestCreateIsIdempotent(t *testing.T) {
	spec := testWorkerSpec()
	client := fake.NewClientset()
	k := NewK8sOrchestrator(client)
	ctx := context.Background()

	first, err := k.Create(ctx, spec)
	if err != nil {
		t.Fatalf("first Create error: %v", err)
	}
	second, err := k.Create(ctx, spec)
	if err != nil {
		t.Fatalf("second Create error: %v", err)
	}
	if second != first {
		t.Errorf("second name = %q, want %q", second, first)
	}

	jobs, err := client.BatchV1().Jobs(spec.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs.Items) != 1 {
		t.Errorf("jobs = %d, want 1", len(jobs.Items))
	}
	configMaps, err := client.CoreV1().ConfigMaps(spec.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatalf("list configmaps: %v", err)
	}
	if len(configMaps.Items) != 1 {
		t.Errorf("configmaps = %d, want 1", len(configMaps.Items))
	}
	cm, err := client.CoreV1().ConfigMaps(spec.Namespace).Get(ctx, spec.Name+"-shards", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get configmap: %v", err)
	}
	if len(cm.OwnerReferences) != 1 {
		t.Errorf("idempotent Create dropped configmap owner references: %#v", cm.OwnerReferences)
	}
}

func TestCreateUpdatesExistingConfigMap(t *testing.T) {
	spec := testWorkerSpec()
	ctx := context.Background()
	existing := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name + "-shards",
			Namespace: spec.Namespace,
		},
		Data: map[string]string{"shards.json": "[]"},
	}
	client := fake.NewClientset(existing)
	k := NewK8sOrchestrator(client)

	if _, err := k.Create(ctx, spec); err != nil {
		t.Fatalf("Create error: %v", err)
	}

	cm, err := client.CoreV1().ConfigMaps(spec.Namespace).Get(ctx, spec.Name+"-shards", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get configmap: %v", err)
	}
	var shards []model.Shard
	if err := json.Unmarshal([]byte(cm.Data["shards.json"]), &shards); err != nil {
		t.Fatalf("shards.json is not valid JSON: %v", err)
	}
	if len(shards) != len(spec.Shards) {
		t.Errorf("shards length = %d, want %d (configmap was not updated)", len(shards), len(spec.Shards))
	}
}

func TestDeleteRemovesJobAndConfigMap(t *testing.T) {
	spec := testWorkerSpec()
	client := fake.NewClientset()
	k := NewK8sOrchestrator(client)
	ctx := context.Background()

	if _, err := k.Create(ctx, spec); err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if err := k.Delete(ctx, spec.Namespace, spec.Name); err != nil {
		t.Fatalf("Delete error: %v", err)
	}

	if _, err := client.BatchV1().Jobs(spec.Namespace).Get(ctx, spec.Name, metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("job get error = %v, want NotFound", err)
	}
	if _, err := client.CoreV1().ConfigMaps(spec.Namespace).Get(ctx, spec.Name+"-shards", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("configmap get error = %v, want NotFound", err)
	}
}

func TestDeleteMissingReturnsNil(t *testing.T) {
	k := NewK8sOrchestrator(fake.NewClientset())
	if err := k.Delete(context.Background(), "loadtest", "does-not-exist"); err != nil {
		t.Errorf("Delete missing = %v, want nil", err)
	}
}

func TestBuildJobUsesRequestedImages(t *testing.T) {
	spec := testWorkerSpec()
	spec.WorkerImage = "custom/worker:v9"
	spec.CaptureImage = "custom/capture:v9"
	k := NewK8sOrchestrator(fake.NewClientset())

	job := k.buildJob(spec)
	containers := job.Spec.Template.Spec.Containers
	if got := findContainer(t, containers, "worker").Image; got != spec.WorkerImage {
		t.Errorf("worker image = %q, want %q", got, spec.WorkerImage)
	}
	if got := findContainer(t, containers, "capture").Image; got != spec.CaptureImage {
		t.Errorf("capture image = %q, want %q", got, spec.CaptureImage)
	}
}

func TestBuildJobMountsCaptureScriptConfigMap(t *testing.T) {
	spec := testWorkerSpec()
	spec.CaptureScriptConfigMap = "my-capture-script"
	k := NewK8sOrchestrator(fake.NewClientset())

	job := k.buildJob(spec)
	capture := findContainer(t, job.Spec.Template.Spec.Containers, "capture")
	if len(capture.Command) != 1 || capture.Command[0] != "/scripts/capture.sh" {
		t.Errorf("capture command = %v, want [/scripts/capture.sh]", capture.Command)
	}
	if got := findMount(t, capture.VolumeMounts, "capture-script"); got.MountPath != "/scripts" || !got.ReadOnly {
		t.Errorf("capture-script mount = %#v, want /scripts readOnly", got)
	}
	vol := findVolume(t, job.Spec.Template.Spec.Volumes, "capture-script")
	if vol.ConfigMap == nil || vol.ConfigMap.Name != "my-capture-script" {
		t.Errorf("capture-script volume = %#v, want configmap my-capture-script", vol.VolumeSource)
	}
}

func TestBuildJobMountsLMEKeySecret(t *testing.T) {
	spec := testWorkerSpec()
	spec.LMEKeySecret = "lme-key"
	spec.LMEKeySecretKey = "public.pem"
	spec.Env["LME_PUBLIC_KEY_FILE"] = "/etc/lme/public.pem"
	k := NewK8sOrchestrator(fake.NewClientset())

	job := k.buildJob(spec)
	pod := job.Spec.Template
	worker := findContainer(t, pod.Spec.Containers, "worker")

	if got := findEnv(t, worker.Env, "LME_PUBLIC_KEY_FILE").Value; got != "/etc/lme/public.pem" {
		t.Errorf("LME_PUBLIC_KEY_FILE = %q, want /etc/lme/public.pem", got)
	}
	if got := findMount(t, worker.VolumeMounts, "lme-key"); got.MountPath != "/etc/lme" {
		t.Errorf("lme-key mount = %q, want /etc/lme", got.MountPath)
	}
	vol := findVolume(t, pod.Spec.Volumes, "lme-key")
	if vol.Secret == nil || vol.Secret.SecretName != "lme-key" {
		t.Fatalf("lme-key volume = %#v, want secret lme-key", vol.VolumeSource)
	}
	if len(vol.Secret.Items) != 1 || vol.Secret.Items[0].Key != "public.pem" || vol.Secret.Items[0].Path != "public.pem" {
		t.Errorf("lme-key items = %#v, want public.pem -> public.pem", vol.Secret.Items)
	}
}

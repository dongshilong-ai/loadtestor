{{- define "loadtest.name" -}}
loadtest
{{- end -}}

{{- define "loadtest.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name (include "loadtest.name" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "loadtest.labels" -}}
app.kubernetes.io/name: {{ include "loadtest.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" }}
{{- end -}}

{{- define "loadtest.selectorLabels" -}}
app.kubernetes.io/name: {{ include "loadtest.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "loadtest.apiName" -}}
{{ include "loadtest.fullname" . }}-api
{{- end -}}

{{- define "loadtest.workerJobName" -}}
{{- $suffix := default "run" .Values.worker.runId | trunc 8 | trimSuffix "-" -}}
{{- printf "%s-workers-%s" (include "loadtest.fullname" .) $suffix | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "loadtest.pgSecretName" -}}
{{- if .Values.api.existingPgSecret -}}
{{- .Values.api.existingPgSecret -}}
{{- else -}}
{{- printf "%s-pg" (include "loadtest.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "loadtest.workerSecretName" -}}
{{- if .Values.worker.existingSecret -}}
{{- .Values.worker.existingSecret -}}
{{- else -}}
{{- printf "%s-worker-credentials" (include "loadtest.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "loadtest.workerConfigName" -}}
{{ printf "%s-worker-config" (include "loadtest.fullname" .) }}
{{- end -}}

{{- define "loadtest.pvcName" -}}
{{ printf "%s-captures" (include "loadtest.fullname" .) }}
{{- end -}}

{{- define "loadtest.workerApiBase" -}}
{{- if .Values.worker.apiBaseUrl -}}
{{- .Values.worker.apiBaseUrl -}}
{{- else -}}
{{- printf "http://%s:%v" (include "loadtest.apiName" .) .Values.api.service.port -}}
{{- end -}}
{{- end -}}
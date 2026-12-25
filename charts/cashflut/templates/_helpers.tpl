{{/* SPDX-License-Identifier: Elastic-2.0 */}}

{{- define "cashflut.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "cashflut.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/* The name of the resources of a component. Argument: dict "root" . "component" "api" */}}
{{- define "cashflut.componentName" -}}
{{- printf "%s-%s" (include "cashflut.fullname" .root | trunc (sub 62 (len .component) | int) | trimSuffix "-") .component }}
{{- end }}

{{- define "cashflut.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Selector labels. Argument: dict "root" . "component" "api" */}}
{{- define "cashflut.selectorLabels" -}}
app.kubernetes.io/name: {{ include "cashflut.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name | quote }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* The labels the chart sets itself. Argument: dict "root" . "component" "api" */}}
{{- define "cashflut.chartLabels" -}}
helm.sh/chart: {{ include "cashflut.chart" .root }}
{{ include "cashflut.selectorLabels" . }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
{{- end }}

{{/*
Merges maps, a later one wins. Argument: a list of maps. Sprig's `merge` would replace an empty value.
*/}}
{{- define "cashflut.mergeMaps" -}}
{{- $merged := dict }}
{{- range . }}{{ range $key, $value := . }}{{ $_ := set $merged $key $value }}{{ end }}{{ end }}
{{- with $merged }}{{ toYaml . }}{{ end }}
{{- end }}

{{/*
All labels: `additionalLabels`, then the ones of the pod, then the ones of the chart, which win.
Argument: dict "root" . "component" "api", for a pod also "extra" with its pod labels.
*/}}
{{- define "cashflut.labels" -}}
{{- include "cashflut.mergeMaps" (list .root.Values.additionalLabels .extra (include "cashflut.chartLabels" . | fromYaml)) }}
{{- end }}

{{/*
All annotations: `additionalAnnotations`, then the ones of the pod or resource, which win. Empty without any.
Argument: dict "root" ., with "extra" for the annotations of the pod or resource.
*/}}
{{- define "cashflut.annotations" -}}
{{- include "cashflut.mergeMaps" (list .root.Values.additionalAnnotations .extra) }}
{{- end }}

{{/*
The image reference of a component: the digest when set, else the tag, which defaults to the appVersion.
Argument: dict "root" . "values" .Values.api
*/}}
{{- define "cashflut.image" -}}
{{- if .values.imageDigest -}}
{{ .values.imageRepository }}@{{ .values.imageDigest }}
{{- else -}}
{{ .values.imageRepository }}:{{ default .root.Chart.AppVersion .values.imageTag }}
{{- end -}}
{{- end }}

{{/* The name of the ServiceAccount of a component. Argument: dict "root" . "component" "api" "values" .Values.api */}}
{{- define "cashflut.serviceAccountName" -}}
{{- if .values.serviceAccountCreate -}}
{{- default (include "cashflut.componentName" .) .values.serviceAccountName }}
{{- else -}}
{{- default "default" .values.serviceAccountName }}
{{- end -}}
{{- end }}

{{/* Seconds an API pod gets to stop: the drain delay, the 25 seconds of the server and a margin. */}}
{{- define "cashflut.terminationGracePeriod" -}}
{{- add (int .Values.api.shutdownDrainSeconds) 30 -}}
{{- end }}

{{/*
The security context of a pod. With `hardeningEnabled` the fixed hardened context, else the value
`podSecurityContext`, which may be empty. Argument: the values of the component.
*/}}
{{- define "cashflut.podSecurityContext" -}}
{{- if .hardeningEnabled -}}
fsGroup: 65532
runAsGroup: 65532
runAsNonRoot: true
runAsUser: 65532
seccompProfile:
  type: RuntimeDefault
{{- else if .podSecurityContext -}}
{{ toYaml .podSecurityContext }}
{{- end -}}
{{- end }}

{{/*
The security context of a container. With `hardeningEnabled` the fixed hardened context, else the value
`securityContext`, which may be empty. Argument: the values of the component.
*/}}
{{- define "cashflut.securityContext" -}}
{{- if .hardeningEnabled -}}
allowPrivilegeEscalation: false
capabilities:
  drop:
  - ALL
readOnlyRootFilesystem: true
{{- else if .securityContext -}}
{{ toYaml .securityContext }}
{{- end -}}
{{- end }}

{{- define "cashflut.publicUrl" -}}
{{- if .Values.publicUrl -}}
{{- .Values.publicUrl -}}
{{- else -}}
https://{{ required "set publicUrl or api.ingressHost" .Values.api.ingressHost }}
{{- end -}}
{{- end }}

{{- define "cashflut.appUrl" -}}
{{- if .Values.appUrl -}}
{{- .Values.appUrl -}}
{{- else -}}
https://{{ required "set appUrl or app.ingressHost" .Values.app.ingressHost }}
{{- end -}}
{{- end }}

{{/* The scheduling of a pod. Argument: the values of the component. */}}
{{- define "cashflut.scheduling" -}}
{{- with .priorityClassName }}
priorityClassName: {{ . | quote }}
{{- end }}
{{- with .nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .affinity }}
affinity:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

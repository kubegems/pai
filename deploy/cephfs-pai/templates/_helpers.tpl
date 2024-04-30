
{{- define "cephfs-pai.name" -}}
{{ .Release.Name }}
{{- end -}}

{{/*
Common labels
*/}}
{{- define "cephfs-pai.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ include "cephfs-pai.name" . }}
{{- end }}

{{- define "cephfs-pai.node-selector" -}}
{{- include "common.tplvalues.render" (dict "value" .Values.global.nodeSelector "context" $) -}}
{{- end -}}

















{{/*
Expand the name of the chart.
*/}}
{{- define "cephfs-pai.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "cephfs-pai.fullname" -}}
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

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "cephfs-pai.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}



{{/*
Selector labels
*/}}
{{- define "cephfs-pai.selectorLabels" -}}
app.kubernetes.io/name: {{ include "cephfs-pai.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "cephfs-pai.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "cephfs-pai.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

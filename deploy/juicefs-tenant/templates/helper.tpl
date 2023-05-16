{{- define "juicefs-tenant.name" -}}
{{ .Release.Name }}
{{- end -}}

{{- define "juicefs-tenant.secret.name" -}}
{{ include "juicefs-tenant.name" . }}-secret
{{- end -}}

{{- define "juicefs-tenant.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ include "juicefs-tenant.name" . }}
{{- end -}}

{{- define "juicefs-tenant.ingress.host" -}}
{{ .Values.gateway.ingress.host }}
{{- end -}}

{{- define "juicefs-tenant.secret.metaurl" -}}
{{- if .Values.s3.metaurl -}}
    {{- .Values.s3.metaurl -}}
{{- else -}}
    {{- printf "%s-redis-headless:6379/0" .Release.Name -}}
{{- end -}}
{{- end -}}

{{- define "juicefs-tenant.secret.bucket" -}}
{{- if .Values.s3.pathStyle -}}
{{- printf "%s/%s" .Values.s3.endpoint .Values.s3.bucket  -}}
{{- else -}}
{{- printf "%s/%s" .Values.s3.endpoint .Values.s3.bucket  -}}
{{- end -}}
{{- end -}}
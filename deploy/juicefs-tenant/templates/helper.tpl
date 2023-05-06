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

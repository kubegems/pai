{{/*
{{ include "juicefs-tenant.images.image" ( dict "imageRoot" .Values.path.to.the.image "global" .Values.global "root" $) }}
*/}}
{{- define "juicefs-tenant.images.image" -}}
{{- $registryName := .imageRoot.registry -}}
{{- $repositoryName := .imageRoot.repository -}}
{{- $tag := .imageRoot.tag | toString -}}
{{- if and .global .global.imageRegistry }}
    {{- $registryName = .global.imageRegistry -}}
{{- end -}}
{{- if and .global .global.imageRegistry }}
    {{- $registryName = .global.imageRegistry -}}
{{- end -}}
{{- if $registryName }}
    {{- printf "%s/%s:%s" $registryName $repositoryName $tag -}}
{{- else -}}
    {{- printf "%s:%s" $repositoryName $tag -}}
{{- end -}}
{{- end -}}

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
{{- if .Values.meta.url -}}
    {{- if and (contains "tikv" .Values.meta.url) (hasSuffix ":2379" .Values.meta.url) -}}
        {{- printf "%s/%s" .Values.meta.url (include "juicefs-tenant.name" .) -}}
    {{- else -}}
        {{- .Values.meta.url -}}
    {{- end -}}
{{- else -}}
    {{- printf "%s-redis-headless:6379/0" .Release.Name -}}
{{- end -}}
{{- end -}}

{{- define "juicefs-tenant.secret.bucket" -}}
{{- if eq .Values.s3.storage "ceph" -}}
{{ .Values.s3.endpoint }}
{{- else -}}
{{- if .Values.s3.pathStyle -}}
{{- printf "%s/%s" .Values.s3.endpoint (include "juicefs-tenant.bucket" .)  -}}
{{- else -}}
{{- $url := urlParse .Values.s3.endpoint -}}
{{- $_ := set $url "host" (printf "%s.%s" (include "juicefs-tenant.bucket" .) $url.host)  -}}
{{- urlJoin $url  -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "juicefs-tenant.bucket" -}}
{{- if .Values.s3.bucket -}}
{{ .Values.s3.bucket }}
{{- else -}}
{{- include "juicefs-tenant.canonical" . -}}
{{- end -}}
{{- end -}}

{{- define "juicefs-tenant.canonical" -}}
{{ printf "pai-%s" ( .Release.Name | replace "_" "-" | trimAll " " | lower) }}
{{- end -}}

{{- define "juicefs-tenant.node-selector" -}}
{{- include "common.tplvalues.render" (dict "value" .Values.global.nodeSelector "context" $) -}}
{{- end -}}

{{- define "common.tplvalues.render" -}}
    {{- if typeIs "string" .value }}
        {{- tpl .value .context }}
    {{- else }}
        {{- tpl (.value | toYaml) .context }}
    {{- end }}
{{- end -}}
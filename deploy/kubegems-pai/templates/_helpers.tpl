{{/*
Return the proper image name
{{ include "common.images.image" ( dict "imageRoot" .Values.path.to.the.image "global" $) }}
*/}}
{{- define "kubegems-pai.images.image" -}}
{{- $registryName := .imageRoot.registry -}}
{{- $repositoryName := .imageRoot.repository -}}
{{- $tag := .imageRoot.tag | toString -}}
{{- if or (not $tag) (eq $tag "latest") -}}
    {{- $tag = printf "v%s" .root.Chart.AppVersion | toString -}}
{{- end -}}
{{- if .global.kubegemsVersion }}
    {{- $tag = .global.kubegemsVersion | toString -}}
{{- end }}
{{- if .global.imageRegistry }}
    {{- $registryName = .global.imageRegistry -}}
{{- end -}}
{{- if $registryName }}
    {{- printf "%s/%s:%s" $registryName $repositoryName $tag -}}
{{- else -}}
    {{- printf "%s:%s" $repositoryName $tag -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.mongo.name" -}}
{{- include "common.names.dependency.fullname" (dict "chartName" "mongodb" "chartValues" .Values.mongodb "context" $) -}}
{{- end -}}

{{- define "kubegems-pai.mongo.address" -}}
{{ printf "%s:%d" (include "kubegems-pai.mongo.name" .) 27017 }}
{{- end -}}

{{- define "kubegems-pai.fullname" -}}
{{- printf "%s" (include "common.names.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "kubegems-pai.api.fullname" -}}
{{- printf "%s-api" (include "common.names.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "kubegems-pai.node.fullname" -}}
{{- printf "%s-node" (include "common.names.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "kubegems-pai.controller.fullname" -}}
{{- printf "%s-controller" (include "common.names.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "kubegems-pai.controller.ingressSecretName" -}}
{{- if .Values.controller.ingress.tls.existsSecretName -}}
    {{- .Values.controller.ingress.tls.existsSecretName -}}
{{- else -}}
    {{- if .Values.controller.ingress.tls.certData -}}
    {{- printf "%s-controller-ingress-tls" (include "common.names.fullname" .) | trunc 63 | trimSuffix "-" -}}
    {{- end -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.node.serviceAccountName" -}}
{{- if .Values.node.serviceAccount.create -}}
    {{ default (include "kubegems-pai.node.fullname" .) .Values.node.serviceAccount.name }}
{{- else -}}
    {{ default "default" .Values.node.serviceAccount.name }}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.controller.serviceAccountName" -}}
{{- if .Values.controller.serviceAccount.create -}}
    {{ default (include "kubegems-pai.controller.fullname" .) .Values.controller.serviceAccount.name }}
{{- else -}}
    {{ default "default" .Values.controller.serviceAccount.name }}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.controller.webhook.fullname" -}}
{{- printf "%s" (include "kubegems-pai.controller.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "kubegems-pai.controller.image" -}}
{{ include "kubegems-pai.images.image" (dict "imageRoot" .Values.controller.image "global" .Values.global "root" .) }}
{{- end -}}

{{- define "kubegems-pai.node.image" -}}
{{ include "kubegems-pai.images.image" (dict "imageRoot" .Values.node.image "global" .Values.global "root" .) }}
{{- end -}}

{{- define "kubegems-pai.api.image" -}}
{{ include "kubegems-pai.images.image" (dict "imageRoot" .Values.api.image "global" .Values.global "root" .) }}
{{- end -}}

{{- define "kubegems-pai.imagePullSecrets" -}}
{{- include "common.images.pullSecrets" (dict "images" (list .Values.api.image .Values.node.image .Values.controller.image ) "global" .Values.global) -}}
{{- end -}}

{{/* Start mysql config section */}}
{{- define "kubegems-pai.mysql.fullname" -}}
{{- include "common.names.dependency.fullname" (dict "chartName" "mysql" "chartValues" .Values.mysql "context" $) -}}
{{- end -}}

{{- define "kubegems-pai.postgresql.fullname" -}}
{{- include "common.names.dependency.fullname" (dict "chartName" "postgresql" "chartValues" .Values.postgresql "context" $) -}}
{{- end -}}

{{- define "kubegems-pai.database.host" -}}
{{- if .Values.mysql.enabled -}}
    {{- printf "%s-headless" (include "kubegems-pai.mysql.fullname" .)  | trunc 63 | trimSuffix "-" -}}
{{- else if .Values.postgresql.enabled -}}
    {{- include "common.names.dependency.fullname" (dict "chartName" "postgresql" "chartValues" .Values.postgresql "context" $) -}}
{{- else if .Values.externalDatabase.enabled -}}
    {{- .Values.externalDatabase.host -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.port" -}}
{{- if .Values.mysql.enabled -}}
    {{- default "3306" .Values.mysql.primary.service.port -}}
{{- else if .Values.postgresql.enabled -}}
    {{- default "5432" .Values.postgresql.primary.service.ports.postgresql -}}
{{- else if and .Values.externalDatabase.enabled .Values.externalDatabase.port -}}
    {{- .Values.externalDatabase.port -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.username" -}}
{{- if .Values.mysql.enabled -}}
    {{- if .Values.mysql.auth.username -}}
        {{- .Values.mysql.auth.username -}}
    {{- else -}}
        {{- "root" -}}
    {{- end -}}
{{- else if .Values.postgresql.enabled -}}
    {{- if .Values.postgresql.auth.username -}}
        {{- .Values.postgresql.auth.username -}}
    {{- else -}}
        {{- "postgres" -}}
    {{- end -}}
{{- else if .Values.externalDatabase.enabled -}}
    {{- .Values.externalDatabase.username -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.password" -}}
{{- if .Values.mysql.enabled -}}
    {{ .Values.mysql.auth.password }}
{{- else if .Values.postgresql.enabled -}}
    {{ .Values.postgresql.auth.password }}
{{- else if .Values.externalDatabase.enabled -}}
    {{- .Values.externalDatabase.password -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.password.secret" -}}
{{- if .Values.mysql.enabled -}}
    {{- if .Values.mysql.auth.existingSecret -}}
        {{- .Values.mysql.auth.existingSecret -}}
    {{- else -}}
        {{- include "kubegems-pai.mysql.fullname" . -}}
    {{- end -}}
{{- else if .Values.postgresql.enabled -}}
    {{- if .Values.postgresql.auth.existingSecret -}}
        {{- .Values.postgresql.auth.existingSecret -}}
    {{- else -}}
        {{- include "kubegems-pai.postgresql.fullname" . -}}
    {{- end -}}
{{- else if .Values.externalDatabase.enabled -}}
    {{- .Values.externalDatabase.existingSecret -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.password.secret.key" -}}
{{- if .Values.mysql.enabled -}}
    {{- printf "%s" "mysql-root-password" -}}
{{- else if .Values.postgresql.enabled -}}
    {{- printf "%s" "postgres-password" -}}
{{- else if and .Values.externalDatabase.enabled .Values.externalDatabase.existingSecret -}}
    {{- if .Values.externalDatabase.existingSecretPasswordKey -}}
        {{- .Values.externalDatabase.existingSecretPasswordKey -}}
    {{- else -}}
        {{- printf "%s" "database-password" -}}
    {{- end -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.database" -}}
{{- if and .Values.mysql.enabled .Values.mysql.auth.database -}}
    {{- .Values.mysql.auth.database -}}
{{- else if and .Values.postgresql.enabled .Values.postgresql.auth.database -}}
    {{- .Values.postgresql.auth.database -}}
{{- else if and .Values.externalDatabase.enabled .Values.externalDatabase.database -}}
    {{- .Values.externalDatabase.database -}}
{{- end -}}
{{- end -}}

{{- define "kubegems-pai.database.driver" -}}
{{- if .Values.mysql.enabled -}}
    {{- printf "%s" "mysql" -}}
{{- else if .Values.postgresql.enabled -}}
    {{- printf "%s" "postgres" -}}
{{- else if .Values.externalDatabase.enabled -}}
    {{- .Values.externalDatabase.driver -}}
{{- end -}}
{{- end -}}

{{/*End mysql config section*/}}

{{- define "kubegems-pai.common.env" }}
- name: LOG_LEVEL
  value: {{ .Values.api.logLevel }}
- name: DATABASE_ADDR
  value: {{ printf "%s:%s" (include "kubegems-pai.database.host" .) (include "kubegems-pai.database.port" .) | quote }}
- name: DATABASE_USERNAME
  value: {{ include "kubegems-pai.database.username" . | quote }}
- name: DATABASE_PASSWORD
  {{- if not (include "kubegems-pai.database.password.secret" .) }}
  value: {{ include "kubegems-pai.database.password" . | b64enc }}
  {{- else }}
  valueFrom:
    secretKeyRef:
      name: {{ include "kubegems-pai.database.password.secret" . }}
      key: {{ include "kubegems-pai.database.password.secret.key" . }}
  {{- end }}
- name: DATABASE_DATABASE
  value: {{ include "kubegems-pai.database.database" . | quote }}
- name: DATABASE_DRIVER
  value: {{ include "kubegems-pai.database.driver" . | quote }}
{{- if .Values.api.oidc.issuer }}
- name: OIDC_ISSUER
  value: {{ .Values.api.oidc.issuer | quote }}
{{- end }}
- name: MONGO_ADDR
  value: {{ include "kubegems-pai.mongo.address" . | quote }}
- name: MONGO_USERNAME
  value: root
- name: MONGO_PASSWORD
  valueFrom:
    secretKeyRef:
        name: {{ include "kubegems-pai.mongo.name" . | quote }}
        key: mongodb-root-password
{{- end }}
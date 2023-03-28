# syntax=docker/dockerfile:1

FROM alpine
# TARGETOS TARGETARCH already set by '--platform'
ARG TARGETOS TARGETARCH
COPY kubegems-pai-${TARGETOS}-${TARGETARCH} /app/kubegems-pai
WORKDIR /app
ENTRYPOINT ["/app/kubegems-pai"]

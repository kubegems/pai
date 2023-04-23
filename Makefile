BUILD_DATE?=$(shell date -u +'%Y-%m-%dT%H:%M:%SZ')
GIT_VERSION?=$(shell git describe --tags --dirty --abbrev=0 2>/dev/null || git symbolic-ref --short HEAD)
GIT_COMMIT?=$(shell git rev-parse HEAD 2>/dev/null)
GIT_BRANCH?=$(shell git symbolic-ref --short HEAD 2>/dev/null)
VERSION?=$(shell echo "${GIT_VERSION}" | sed -e 's/^v//') # semver version without 'v' prefix

BIN_DIR?=bin
PLATFORM?=linux/amd64,linux/arm64
IMAGE_REGISTRY?=harbor.cloudminds.com
IMAGE_TAG=${GIT_VERSION}

GOPACKAGE=$(shell go list -m)
ldflags+=-w -s
ldflags+=-X '${GOPACKAGE}/pkg/version.gitVersion=${GIT_VERSION}'
ldflags+=-X '${GOPACKAGE}/pkg/version.gitCommit=${GIT_COMMIT}'
ldflags+=-X '${GOPACKAGE}/pkg/version.buildDate=${BUILD_DATE}'

##@ All
all: lint build image ## build all

##@ General

# The help target prints out all targets with their descriptions organized
# beneath their categories. The categories are represented by '##@' and the
# target descriptions by '##'. The awk commands is responsible for reading the
# entire set of makefiles included in this invocation, looking for lines of the
# file as xyz: ## something, and then pretty-format the target and help. Then,
# if there's a line with ##@ something, that gets pretty-printed as a category.
# More info on the usage of ANSI control characters for terminal formatting:
# https://en.wikipedia.org/wiki/ANSI_escape_code#SGR_parameters
# More info on the awk command:
# http://linuxcommand.org/lc3_adv_awk.php

help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

generate: generate-apis license  ## Generate all

generate-apis:
	$(CONTROLLER_GEN) paths="./pkg/apis/pai/..." crd  output:crd:artifacts:config=deploy/kubegems-pai/crds
	$(CONTROLLER_GEN) paths="./pkg/..." object

.PHONY: license
license:
	docker run -it -v ${PWD}:/src ghcr.io/google/addlicense -f boilerplate.txt -ignore '**/**.yaml' -ignore Dockerfile  .

lint: ## Static code check.
	${LINTER} run ./...

define go-build
	@echo "Building ${1}/${2}"
	@CGO_ENABLED=0 GOOS=${1} GOARCH=$(2) go build -gcflags=all="-N -l" -ldflags="${ldflags}" -o ${BIN_DIR}/kubegems-pai-$(1)-$(2) cmd/kubegems-pai/main.go
endef
##@ Build
build:
	- mkdir -p ${BIN_DIR}
	$(call go-build,linux,amd64)
	$(call go-build,linux,arm64)

image: ## Build local container image.
	docker build -t kubegems/kubegems-pai:$(IMAGE_TAG) --load -f Dockerfile ${BIN_DIR}

image-push: ## Build multi platform container image and push.
	docker build --platform=${PLATFORM} --push -t ${IMAGE_REGISTRY}/kubegems/kubegems-pai:$(IMAGE_TAG) -f Dockerfile ${BIN_DIR}

clean:
	- rm -rf ${BIN_DIR}

CONTROLLER_GEN = ${BIN_DIR}/controller-gen
controller-gen: ## Download controller-gen locally if necessary.
	GOBIN=$(abspath ${BIN_DIR}) go install sigs.k8s.io/controller-tools/cmd/controller-gen@v0.11.3

LINTER = ${BIN_DIR}/golangci-lint
linter: ## Download controller-gen locally if necessary.
	GOBIN=$(abspath ${BIN_DIR}) go install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.52.2

K8S_VERSION = 1.25.0
setup-envtest: ## setup operator test environment
	go install sigs.k8s.io/controller-runtime/tools/setup-envtest@latest
	setup-envtest use ${K8S_VERSION}
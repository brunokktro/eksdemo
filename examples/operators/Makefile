# The operators of the labs: ChallengeScenario and EphemeralWorkspace.
# Everything here needs Go, kubectl and, for an image, Docker. kubectl renders the manifests of config/ itself
# ("kubectl kustomize"), so no other tool is downloaded.

# The image of the manager, for "make docker-build docker-push deploy".
IMG ?= labs-operator:dev
# The platform of the nodes of the cluster.
PLATFORM ?= linux/amd64
CONTAINER_TOOL ?= docker
# Extra flags of the image build, for example: BUILD_ARGS="--build-arg GOPROXY=direct"
BUILD_ARGS ?=
# The tool that writes the CRDs, the ClusterRole and the DeepCopy methods from the Go types and their markers.
CONTROLLER_GEN ?= go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.18.0

.PHONY: help
help: ## What each target does.
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

##@ Development

.PHONY: generate
generate: ## Write the CRDs, the ClusterRole and the DeepCopy methods again, after a change of api/ or of a marker.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: test
test: ## Run the tests. They use a fake client: no cluster is needed.
	go vet ./...
	go test ./...

##@ On a cluster, with the manager on this computer

.PHONY: install
install: ## Create the two CRDs in the cluster of the current kubeconfig context.
	kubectl apply -k config/crd

.PHONY: run
run: ## Run the manager on this computer, against the cluster of the current context. Stop it with Ctrl+C.
	go run ./cmd/main.go

.PHONY: uninstall
uninstall: ## Delete the two CRDs, and with them every ChallengeScenario and EphemeralWorkspace.
	kubectl delete -k config/crd --ignore-not-found

##@ On a cluster, with the manager in the cluster

.PHONY: docker-build
docker-build: ## Build the image of the manager: make docker-build IMG=<registry>/labs-operator:<tag>
	$(CONTAINER_TOOL) build --platform $(PLATFORM) $(BUILD_ARGS) -t $(IMG) .

.PHONY: docker-push
docker-push: ## Push the image.
	$(CONTAINER_TOOL) push $(IMG)

.PHONY: deploy
deploy: ## Create the CRDs, the service account, the roles and the Deployment of the manager, with the image IMG.
	kubectl kustomize config/default | sed 's#image: controller:latest#image: $(IMG)#' | kubectl apply -f -

.PHONY: eksdemo-manifest
eksdemo-manifest: ## Write the manifest that "eksdemo install example-operators" applies, after a change of config/.
	kubectl kustomize config/default > ../../pkg/application/example/operators/manifest.yaml

.PHONY: undeploy
undeploy: ## Delete what "make deploy" created, the CRDs and their objects included.
	kubectl kustomize config/default | kubectl delete --ignore-not-found -f -

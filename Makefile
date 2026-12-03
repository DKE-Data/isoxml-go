# The root module and the efdi sub-module are separate Go modules; every
# target runs in both.
MODULES := . efdi

all: tidy vet lint test

.PHONY: test
test:
	for m in $(MODULES); do (cd $$m && go test -race ./...) || exit 1; done

.PHONY: tidy
tidy:
	for m in $(MODULES) efdi/internal/tools; do (cd $$m && go mod tidy) || exit 1; done

.PHONY: vet
vet:
	for m in $(MODULES); do (cd $$m && go vet ./...) || exit 1; done

.PHONY: lint
lint:
	for m in $(MODULES); do (cd $$m && golangci-lint run ./...) || exit 1; done

# Regenerates the EFDI Go code from efdi/proto with the pinned buf and
# protoc-gen-go.
.PHONY: generate
generate:
	cd efdi && go generate ./...

.PHONY: gorelease
gorelease:
	goreleaser release --clean

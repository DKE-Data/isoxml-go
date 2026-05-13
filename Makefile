all: tidy vet test

.PHONY: test
test:
	go test ./...

.PHONY: tidy
tidy:
	go mod tidy

.PHONY: vet
vet:
	go vet ./...

.PHONY: gorelease
gorelease:
	goreleaser release --clean

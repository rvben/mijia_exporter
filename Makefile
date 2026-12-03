.PHONY: build release-snapshot release-tag

build:
	GOOS=linux go build .

release-snapshot:
	goreleaser release --clean --snapshot

release-tag:
	goreleaser release --clean

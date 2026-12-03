.PHONY: ci test vet run build build_arm deploy ssh remote_run release-snapshot release-tag

ci: test vet build build_arm

test:
	go test ./...

vet:
	go vet ./...

run:
	go run .

build:
	GOOS=linux go build .

build_arm:
	GOOS=linux GOARCH=arm GOARM=7 go build .

deploy:
	ansible-playbook -i inventory.ini site.yml

ssh remote_run:
	@test -n "$(SSH_TARGET)" || { echo "Set SSH_TARGET to user@host"; exit 1; }
	ssh "$(SSH_TARGET)" $(if $(filter remote_run,$@),sudo /usr/local/bin/mijia_exporter -c /etc/mijia_exporter.yml -v)

release-snapshot:
	goreleaser release --clean --snapshot

release-tag:
	goreleaser release --clean

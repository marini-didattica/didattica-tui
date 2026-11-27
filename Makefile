.PHONY: build run test vet fmt

build:
	go build -o didattica-tui .

run:
	go run . --root ../materiale

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

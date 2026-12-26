VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet fmt clean

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/tooldex ./cmd/tooldex

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin

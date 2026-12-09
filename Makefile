.PHONY: build test vet fmt docker clean

BINARY  := atp
VERSION ?= 1.0.0
LDFLAGS := -s -w -X main.version=$(VERSION)

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) .

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './.scratch/*')

docker:
	docker build --build-arg VERSION=$(VERSION) -t azzurrotech/atp:$(VERSION) .

clean:
	rm -rf bin/
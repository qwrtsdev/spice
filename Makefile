VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
FLAGS   := -trimpath -ldflags "-s -w -X main.version=$(VERSION)"
SYSTEMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

export CGO_ENABLED := 0

.PHONY: build all test clean $(SYSTEMS)

# dist/spice for this computer
build:
	go build $(FLAGS) -o dist/ .

# dist/spice-<system>-<cpu> for every supported system
all: $(SYSTEMS)

$(SYSTEMS):
	GOOS=$(@D) GOARCH=$(@F) go build $(FLAGS) -o dist/spice-$(@D)-$(@F)$(if $(filter windows,$(@D)),.exe) .

test:
	go vet ./...
	go test ./...

clean:
	rm -rf dist

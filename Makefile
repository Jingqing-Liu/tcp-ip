GOCMD := go
GOBUILD := $(GOCMD) build
GOCLEAN := $(GOCMD) clean
GOTEST := $(GOCMD) test
BINARY_NAME1 := ./bin/vhost
BINARY_NAME2 := ./bin/vrouter

all: build

build:
	$(GOBUILD) -o $(BINARY_NAME1) ./cmd/vhost
	$(GOBUILD) -o $(BINARY_NAME2) ./cmd/vrouter

clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME1) $(BINARY_NAME2)

.PHONY: all build clean
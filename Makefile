# Makefile

# 定义变量
GOCMD := go
GOBUILD := $(GOCMD) build
GOCLEAN := $(GOCMD) clean
GOTEST := $(GOCMD) test
BINARY_NAME := vrouter

# 构建目标
all: build

build:
	$(GOBUILD) -o $(BINARY_NAME) ./cmd/vrouter

clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME)

test:
	$(GOTEST) -v ./...

run:
	./$(BINARY_NAME) --config path/to/config.lnx

.PHONY: all build clean test run
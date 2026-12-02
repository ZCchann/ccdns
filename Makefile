GOPATH ?= $(shell go env GOPATH)

ifeq "$(GOPATH)" ""
  $(error Please set the environment variable GOPATH before running `make`)
endif

GO        := GO111MODULE=on CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go
GOBUILD   := $(GO) build
GOCLEAN   := $(GO) clean
GOLINT    := golangci-lint

APP       := ccdns
BIN_DIR   := bin

# 编译时间
COMPILE_TIME = $(shell date +"%Y-%m-%d %H:%M:%S")

# 取版本号
VERSION = $(shell git describe --tags --abbrev=0 2>/dev/null || echo unknown)

.PHONY: fmt test lint clean build pack

fmt:
        $(info ******************** checking formatting ********************)
        gofmt -s -w ./

test:
        $(info ******************** running tests ********************)
        go test $(shell go list ./... | grep -v /test)

lint:
        $(info ******************** running lint tools ********************)
        $(GOLINT) run -v

build:
        @mkdir -p $(BIN_DIR)/conf
        @$(GOBUILD) -o ./$(BIN_DIR)/$(APP) ./main.go
        @cp conf/config.json.default $(BIN_DIR)/conf/config.json.default


pack: build
        @rm -f ./$(APP).*.zip
        @cd $(BIN_DIR) && zip -qr ../$(APP).$(VERSION).zip ./*

clean:
        @rm -f $(APP).*.zip
        @rm -rf $(BIN_DIR)
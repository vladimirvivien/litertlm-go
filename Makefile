.PHONY: build vet test lint fmt fix tidy all clean

# Default target: everything CI runs, locally.
all: fix fmt build vet test lint

fix:
	go fix ./...

fmt:
	go fmt ./...

build:
	go build ./...

vet:
	go vet ./...

test:
	go test -race ./...

# Integration tests in pkg/litertlm/ exercise a real .litertlm model.
# They skip when testing.Short() is set or when either env var below
# is unset. `go test ./...` without env vars and `go test -short ./...`
# both skip them.
#
# To run them, leave -short off and set:
#   LITERTLM_TEST_LIB          = staging dir holding the C-API shared libraries
#   LITERTLM_TEST_MODEL        = absolute path to an LLM .litertlm file
#   LITERTLM_TEST_EMBED_MODEL  = absolute path to an embedding .litertlm file
#   LITERTLM_TEST_VIDEO_MODEL  = optional path to a video-capable .litertlm file
#   LITERTLM_TEST_MODELS_DIR   = optional dir of .litertlm files for TestModelMatrix
#   LITERTLM_TEST_BACKEND      = optional backend selector ("cpu" | "gpu")
#   LITERTLM_TEST_REQUIRE_LIVE = set to "1" to fail instead of skip when required
#                                live test env vars are unset

# Requires golangci-lint on $PATH:
#   go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
lint:
	golangci-lint run ./...

tidy:
	go mod tidy

clean:
	go clean ./...

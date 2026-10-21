BINARY := docker-dcontext
PLUGIN_DIR := $(HOME)/.docker/cli-plugins
# VERSION is what the plugin reports to the Docker CLI (metadata Version):
# the release tag on a tagged commit, otherwise tag-distance-sha[-dirty].
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build install test test-race test-help test-e2e test-all

# build compiles the plugin binary (D-15). CGO disabled for a static binary;
# -trimpath for reproducible builds.
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o $(BINARY) ./cmd/dcontext

# install places the binary in the Docker CLI plugin dir with mode 0755 (D-15).
# Updating = overwriting the binary in place (D-16).
install: build
	install -m 755 $(BINARY) $(PLUGIN_DIR)/

# test runs the unit test suite.
test:
	go test ./...

# test-race runs the unit suite under the race detector. It is a separate
# target because the instrumented binary is several times slower to start,
# which is exactly the property that used to break the lock fail-fast timing
# assertion — that test now measures the command, not process startup.
test-race:
	go test -race -count=1 ./...

# test-help runs the daemon-free command-surface tests: the help matrix, the
# hidden-helper exclusion, and the --archive-helper marker protocol (STR-05).
test-help:
	go test ./cmd/dcontext -run 'TestHelp|TestHelper|TestArchiveHelper' -count=1

# test-e2e runs the automated UAT suite (unit + scenarios). No manual steps.
# Depends on build: every scenario installs ./$(BINARY) into an isolated
# DOCKER_CONFIG, so without this the suite either fails 28/28 on a clean tree
# or — worse — silently validates a stale binary.
test-e2e: build
	bash scripts/uat/run.sh

# test-all is the full gate: unit + race + e2e + vet.
test-all: test test-race test-e2e
	go vet ./...

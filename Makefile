BINARY := docker-dcontext
PLUGIN_DIR := $(HOME)/.docker/cli-plugins

.PHONY: build install test test-e2e test-all test-strict-regression

# build compiles the plugin binary (D-15). CGO disabled for a static binary;
# -trimpath for reproducible builds.
build:
	CGO_ENABLED=0 go build -trimpath -o $(BINARY) ./cmd/dcontext

# install places the binary in the Docker CLI plugin dir with mode 0755 (D-15).
# Updating = overwriting the binary in place (D-16).
install: build
	install -m 755 $(BINARY) $(PLUGIN_DIR)/

# test runs the unit test suite.
test:
	go test ./...

# test-e2e runs the automated UAT suite (unit + scenarios). No manual steps.
test-e2e:
	bash scripts/uat/run.sh

# test-strict-regression proves runner rejects skip/missing/duplicate/fail.
test-strict-regression:
	bash scripts/uat/run-strict-regression.sh

# test-all is the full gate: unit + strict runner regression + e2e + vet.
test-all: test-strict-regression test test-e2e
	go vet ./...

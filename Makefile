.PHONY: build serve test test-wasm e2e fuzz fmt vet fix check clean

# The packages that are compiled to WebAssembly, and the runner the Go
# toolchain ships for testing them under Node.js.
WASM_PACKAGES := ./cmd/wasm/... ./internal/wasmrt/... ./pkg/tools/...
WASM_EXEC := $(shell go env GOROOT)/lib/wasm/go_js_wasm_exec

# How long each fuzz target runs.
FUZZTIME ?= 15s

build:
	go run ./cmd/build -out dist

serve:
	go run ./cmd/build -out dist -serve 127.0.0.1:8080

test:
	go test -race -count=1 -shuffle=on ./...

test-wasm:
	GOOS=js GOARCH=wasm go test -count=1 -exec "$(WASM_EXEC)" $(WASM_PACKAGES)

# Builds the site and drives it in a headless Chromium or Chrome, found
# through CHROME_BIN or on the PATH.
e2e:
	go test -count=1 -tags=e2e ./e2e

fuzz:
	go test -run='^$$' -fuzz='^FuzzScrub$$' -fuzztime=$(FUZZTIME) ./pkg/tools/metadatascrubber
	go test -run='^$$' -fuzz='^FuzzArchive$$' -fuzztime=$(FUZZTIME) ./pkg/tools/archive
	go test -run='^$$' -fuzz='^FuzzDecrypt$$' -fuzztime=$(FUZZTIME) ./pkg/tools/envelope
	go test -run='^$$' -fuzz='^FuzzLegacyPayload$$' -fuzztime=$(FUZZTIME) ./pkg/tools/envelope
	go test -run='^$$' -fuzz='^FuzzRoundTrip$$' -fuzztime=$(FUZZTIME) ./pkg/tools/textencode

fmt:
	gofmt -w .

vet:
	go vet ./...
	GOOS=js GOARCH=wasm go vet $(WASM_PACKAGES)
	go vet -tags=e2e ./e2e

# Fails, showing the change, where the code could use a newer Go idiom.
fix:
	go fix -diff ./...
	GOOS=js GOARCH=wasm go fix -diff $(WASM_PACKAGES)
	go fix -diff -tags=e2e ./e2e

# Everything the continuous integration checks, except fuzzing.
check:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "not formatted with gofmt:"; echo "$$unformatted"; exit 1; fi
	go mod verify
	go mod tidy -diff
	$(MAKE) vet fix test test-wasm e2e

clean:
	rm -rf dist

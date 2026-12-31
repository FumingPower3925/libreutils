.PHONY: build serve test vet clean

build:
	go run ./cmd/build -out dist

serve:
	go run ./cmd/build -out dist -serve 127.0.0.1:8080

test:
	go test -race -count=1 ./...

vet:
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./cmd/wasm/...

clean:
	rm -rf dist

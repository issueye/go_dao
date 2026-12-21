GO ?= go
export CGO_ENABLED ?= 0
VERSION ?= 0.2.0
LDFLAGS := -s -w -X vessel/internal/core.AppVersion=$(VERSION)

ifeq ($(OS),Windows_NT)
EXE := .exe
else
EXE :=
endif

.PHONY: fmt fmt-check vet mygo-vet test check bench bench-runtime tidy run build build-linux build-windows package-windows package-linux clean

fmt:
	gofmt -w cmd internal

fmt-check:
	@files="$$(gofmt -l cmd internal)"; \
	if [ -n "$$files" ]; then \
		echo "These files need gofmt:"; \
		echo "$$files"; \
		exit 1; \
	fi

vet:
	$(GO) vet -p=2 ./...

mygo-vet:
	$(GO) tool mygo vet .

test:
	$(GO) test -count=1 -timeout 10m ./...

check: fmt-check vet mygo-vet test

bench:
	$(GO) test -run '^$$' -bench . -benchmem ./internal/core ./internal/app

bench-runtime:
	VESSEL_BENCH_RUNTIME=1 $(GO) test -run '^$$' -bench Runtime -benchtime 3x -timeout 10m ./internal/core

tidy:
	$(GO) mod tidy

run:
	$(GO) run ./cmd/vessel

build:
	mkdir -p dist
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/vessel$(EXE) ./cmd/vessel

build-linux:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/vessel-linux-amd64 ./cmd/vessel

build-windows:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o dist/vessel-windows-amd64.exe ./cmd/vessel

package-windows:
	MYGO_LDFLAGS="-X vessel/internal/core.AppVersion=$(VERSION)" $(GO) tool mygo build -platform windows/amd64 -skip-installer -version $(VERSION)

package-linux:
	MYGO_LDFLAGS="-X vessel/internal/core.AppVersion=$(VERSION)" $(GO) tool mygo build -platform linux/amd64 -version $(VERSION)

clean:
	rm -rf dist

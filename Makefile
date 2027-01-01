.PHONY: build run install test check demo dist

# From the last tag, e.g. 0.1.0, or 0.1.0-3-gabc1234 three commits later.
VERSION ?= $(or $(patsubst v%,%,$(shell git describe --tags --dirty 2>/dev/null)),dev)
PREFIX  ?= $(HOME)/.local
BINDIR  ?= $(PREFIX)/bin
LDFLAGS := -s -w -X github.com/openapi/openapi-alex/cmd.version=$(VERSION)
TARGETS := linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64 windows-arm64

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o alex .

run: build
	./alex

# Alex from these sources, in ~/.local/bin (or make install PREFIX=/usr/local).
install: build
	install -d $(BINDIR)
	install -m 0755 alex $(BINDIR)/.alex.new
	mv -f $(BINDIR)/.alex.new $(BINDIR)/alex
	@echo "installed $$($(BINDIR)/alex --version) in $(BINDIR)"

# -count=1: the terminal tests build alex themselves, which the test cache
# does not see.
test:
	go test -count=1 ./...

check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run gofmt -w ."; exit 1; }
	go vet ./...
	go test ./provider/ -run FuzzParseAnswer -fuzz FuzzParseAnswer -fuzztime 10s
	go test -race -count=1 ./...

# The fake Openapi of the tests, to try Alex with no account and no credit.
# In another terminal: ALEX_DEV_URL=http://127.0.0.1:18200 ./alex
# then /login dev@example.com with the key secret-key.
demo:
	go run ./tests/fakeopenapi 127.0.0.1:18200

# The files of a release: make dist VERSION=0.1.0
dist: $(TARGETS:%=dist-%)
	cp install.sh dist/install.sh
	cd dist && sha256sum $(foreach t,$(TARGETS),alex-$(t)$(if $(findstring windows,$(t)),.zip,.tar.gz)) install.sh > SHA256SUMS

dist-%:
	mkdir -p dist/$*
	CGO_ENABLED=0 GOOS=$(word 1,$(subst -, ,$*)) GOARCH=$(word 2,$(subst -, ,$*)) \
		go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$*/alex$(if $(findstring windows,$*),.exe) .
	cp LICENSE README.md dist/$*/
	cd dist/$* && $(if $(findstring windows,$*),zip -q ../alex-$*.zip alex.exe LICENSE README.md,tar -czf ../alex-$*.tar.gz alex LICENSE README.md)

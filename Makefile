NAME := agent-cockpit
BIN := bin/$(NAME)
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

ifeq ($(shell uname -s),Darwin)
PREFIX ?= /usr/local
else
PREFIX ?= $(HOME)/.local
endif
BINDIR := $(PREFIX)/bin
SUDO = $(shell mkdir -p $(BINDIR) 2>/dev/null; test -w $(BINDIR) || echo sudo)

.PHONY: build test e2e lint install uninstall init clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/$(NAME)

test:
	go test ./...

e2e:
	go test -tags e2e -count=1 ./e2e/

lint:
	go vet -tags e2e ./...
	test -z "$$(gofmt -l .)"

install: build
	$(SUDO) install -d $(BINDIR)
	$(SUDO) install -m 0755 $(BIN) $(BINDIR)/$(NAME)
	$(SUDO) ln -sf $(NAME) $(BINDIR)/agc
	$(SUDO) ln -sf $(NAME) $(BINDIR)/cockpit
	@echo "installed $(BINDIR)/$(NAME) (also as agc)"
	@case ":$$PATH:" in *":$(BINDIR):"*) ;; *) echo "! $(BINDIR) is not on your PATH";; esac
	@for old in $$(which -a cockpit 2>/dev/null | awk '!seen[$$0]++'); do \
		[ "$$old" = "$(BINDIR)/cockpit" ] || echo "! an older cockpit is still at $$old, remove it"; \
	done

uninstall:
	$(SUDO) rm -f $(BINDIR)/$(NAME) $(BINDIR)/agc $(BINDIR)/cockpit

init: install
	$(BINDIR)/$(NAME) init

clean:
	rm -rf bin

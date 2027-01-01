.PHONY: all build skill install test go-test browser-test examples blind-review clean

BIN := bin/livedoc
ASSETS := internal/livedoc/assets/engine.js
WEB := $(shell find web/src -type f) web/scripts/build.mjs web/package.json web/package-lock.json
TEST_DIR := $(CURDIR)/dist/test

all: skill

build: $(ASSETS)
	CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o $(BIN) ./cmd/livedoc

$(ASSETS): $(WEB)
	cd web && npm ci --silent && node scripts/build.mjs

# Rebuilt whole, so nothing removed from the sources lingers.
skill: build
	rm -rf dist/skill
	mkdir -p dist/skill/bin
	cp skill/SKILL.md dist/skill/
	cp -R examples dist/skill/examples
	cp $(BIN) dist/skill/bin/

install: build
	mkdir -p $(HOME)/.local/bin
	cp $(BIN) $(HOME)/.local/bin/

test: go-test browser-test

go-test: build
	mkdir -p $(TEST_DIR)/go-tmp
	TMPDIR=$(TEST_DIR)/go-tmp go test ./...

browser-test: build
	node web/scripts/check-browser.mjs $(BIN) $(TEST_DIR)/browser

examples: build
	mkdir -p dist/examples
	set -e; for doc in examples/*.md; do \
	  $(BIN) render "$$doc" -o "dist/examples/$$(basename "$$doc" .md).html" --no-open; \
	done

# Shuffle two directories of same-named pages into anonymous pairs.
blind-review:
	@test -n "$(A)" -a -n "$(B)" || { echo 'usage: make blind-review A=<dir> B=<dir> [OUT=<new-dir>]' >&2; exit 2; }
	node tools/blind-review.mjs "$(A)" "$(B)" "$(or $(OUT),dist/blind-review)"

clean:
	rm -rf bin web/node_modules internal/livedoc/assets dist/skill dist/test dist/examples

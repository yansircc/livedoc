.PHONY: build template package skill all install test go-test recipe-check interaction-check examples blind-review diagram-check rendered-diagram-check reading-aids-check code-highlight-check math-check clean schema html

BIN := bin/llm-report-html
SCHEMA := internal/schema/schema.json
SCHEMA_MANIFEST_INPUTS := $(shell find internal/schema/manifest-src -type f 2>/dev/null)
SCHEMA_GEN := internal/schema/generate-schema.mjs
TEMPLATE_SRC := template/dist/index.html
TEMPLATE_EMBED := internal/render/html/template.html
TEMPLATE_ASSETS := internal/render/html/assets
TEMPLATE_CATALOG := template/src/generated/catalog.js
TEMPLATE_INPUTS := $(shell find template/src -type f ! -path 'template/src/generated/*') template/index.html template/package.json template/package-lock.json template/vite.config.js template/scripts/build-runtime.mjs
SKILL_DIR := dist/skill
TEST_DIR := dist/test
SAMPLES := $(addprefix examples/,status-report.json option-comparison.json tutorial.json)
EXAMPLES := $(filter-out examples/validation-errors.json,$(wildcard examples/*.json))

# Default: build binary and the unpublished skill artifact.
all: build package

build: schema template-embed
	CGO_ENABLED=0 go build -trimpath -o $(BIN) ./cmd/llm-report-html

schema: $(SCHEMA)
$(SCHEMA): $(SCHEMA_MANIFEST_INPUTS) $(SCHEMA_GEN)
	node $(SCHEMA_GEN)

template-embed: $(TEMPLATE_EMBED)
$(TEMPLATE_EMBED): $(TEMPLATE_SRC)
	cp $< $@
	rm -rf $(TEMPLATE_ASSETS)
	mkdir -p $(TEMPLATE_ASSETS)
	cp template/dist/assets/* $(TEMPLATE_ASSETS)/

template: $(TEMPLATE_SRC)
$(TEMPLATE_SRC): $(TEMPLATE_CATALOG) $(TEMPLATE_INPUTS)
	cd template && npm install --silent && npm run build --silent

$(TEMPLATE_CATALOG): $(SCHEMA) template/scripts/generate-catalog.mjs
	node template/scripts/generate-catalog.mjs

# Rebuild the whole skill folder, so nothing removed from the sources lingers.
package: build
	rm -rf $(SKILL_DIR)
	$(BIN) skill --output-dir $(SKILL_DIR)
	mkdir -p $(SKILL_DIR)/assets/recipes
	cp recipes/*.json $(SKILL_DIR)/assets/recipes/
	cp -R recipes/runtime $(SKILL_DIR)/assets/recipes/
	mkdir -p $(SKILL_DIR)/assets/examples
	cp $(SAMPLES) $(SKILL_DIR)/assets/examples/
	mkdir -p $(SKILL_DIR)/bin
	cp $(BIN) $(SKILL_DIR)/bin/

skill: package

install: build
	cp $(BIN) ~/.local/bin/

# Everything here writes below dist/test, never to a shared temp directory.
test: go-test recipe-check diagram-check rendered-diagram-check reading-aids-check code-highlight-check math-check interaction-check

$(TEST_DIR)/go-tmp:
	mkdir -p $@

go-test: build | $(TEST_DIR)/go-tmp
	TMPDIR=$(CURDIR)/$(TEST_DIR)/go-tmp go test ./...

# A failing command, an invalid report, or an empty list stops the target.
recipe-check: build
	@set -e; count=0; \
	for r in recipes/*.json $(EXAMPLES); do \
	  printf '%-34s ' "$$r"; \
	  $(BIN) validate "$$r"; \
	  count=$$((count + 1)); \
	done; \
	listed=$$($(BIN) recipe list | grep -c '^  [a-z]'); \
	test "$$listed" -eq "$$(ls recipes/*.json | wc -l)"; \
	if $(BIN) validate examples/validation-errors.json 2>/dev/null; then \
	  echo 'examples/validation-errors.json must be rejected' >&2; exit 1; \
	fi; \
	echo "recipe-check ok ($$count reports)"

interaction-check: build
	node template/scripts/check-interactions.mjs $(BIN) $(TEST_DIR)/interactions

diagram-check: build
	cd template && node scripts/check-diagrams.mjs

# Render one fixture, then inspect it in a real browser.
define rendered-check
	@mkdir -p $(TEST_DIR)
	$(BIN) render template/fixtures/$(1).json -o $(TEST_DIR)/$@.html --no-open
	node template/scripts/$(2).mjs $(TEST_DIR)/$@.html
endef

rendered-diagram-check: build
	$(call rendered-check,diagrams,check-rendered-diagrams)

reading-aids-check: build
	$(call rendered-check,reading-aids,check-rendered-reading-aids)

code-highlight-check: build
	$(call rendered-check,reading-aids,check-rendered-code-highlight)

math-check: build
	$(call rendered-check,math,check-rendered-math)

examples: build
	@mkdir -p dist/examples
	@set -e; for doc in $(SAMPLES); do \
	  $(BIN) render "$$doc" -o "dist/examples/$$(basename "$$doc" .json).html" --no-open; \
	done

# Shuffle two directories of same-named reports into anonymous pairs.
blind-review:
	@test -n "$(A)" -a -n "$(B)" || { echo 'usage: make blind-review A=<dir> B=<dir> [OUT=<new-dir>]' >&2; exit 2; }
	node examples/blind-review.mjs "$(A)" "$(B)" "$(or $(OUT),dist/blind-review)"

html: build
	$(BIN) render recipes/calculator.json -o report.html

clean:
	rm -rf bin template/dist template/node_modules
	rm -rf template/src/generated
	rm -rf $(TEMPLATE_ASSETS)
	rm -rf $(SKILL_DIR) $(TEST_DIR)

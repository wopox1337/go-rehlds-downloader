APP     := go-rehlds-downloader
CMD     := ./cmd/downloader
GOFLAGS := -trimpath -ldflags="-s -w"

BIN_DIR := bin
BINARY  := $(BIN_DIR)/$(APP)
LOGS    := $(BINARY).log

DIST_DIR := dist

.PHONY: build run cli tui test clean

build:
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build $(GOFLAGS) -o $(BINARY) $(CMD)

run: build
	./$(BINARY) $(ARGS)

cli: build
	./$(BINARY) --all

tui: build
	./$(BINARY)

test:
	go test ./...

# Release builds are handled by GoReleaser (.github/.goreleaser.yaml), not Make.
clean:
	rm -rf $(BIN_DIR) $(DIST_DIR) rehlds_output
	rm -f $(LOGS) downloader *.log .releases-cache.json .catalog-cache.json

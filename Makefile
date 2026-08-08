.PHONY: build run cli tui test clean

BINARY := downloader
CMD    := ./cmd/downloader

build:
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BINARY) $(CMD)

run: build
	./$(BINARY)

cli: build
	./$(BINARY) --all

tui: build
	./$(BINARY)

test:
	go test ./...

clean:
	rm -f $(BINARY)
	rm -rf rehlds_output/
	rm -f downloader.log
	rm -f .releases-cache.json

# Cross-compilation
build-linux:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BINARY)-linux-amd64 $(CMD)

build-windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BINARY)-windows-amd64.exe $(CMD)

build-darwin:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BINARY)-darwin-arm64 $(CMD)

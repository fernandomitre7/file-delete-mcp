BIN := file-delete-mcp

.PHONY: build clean test

build:
	go build -o $(BIN) .

clean:
	rm -f $(BIN)

test:
	go test -v -race ./...

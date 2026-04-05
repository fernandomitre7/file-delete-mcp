BIN := file-delete-mcp

.PHONY: build clean

build:
	go build -o $(BIN) .

clean:
	rm -f $(BIN)

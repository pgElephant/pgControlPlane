BINARY=pgcontrolplane

.PHONY: build run

build:
	go build -o $(BINARY) ./...

run: build
	./$(BINARY)

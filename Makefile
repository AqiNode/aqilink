.PHONY: build test vet lint release
build:
	CGO_ENABLED=0 go build -o bin/aqilink ./cmd/aqilink
test:
	go test ./...
vet:
	go vet ./...
lint: vet
release:
	mkdir -p dist
	GOOS=linux  GOARCH=amd64 CGO_ENABLED=0 go build -o dist/aqilink-linux-amd64  ./cmd/aqilink
	GOOS=linux  GOARCH=arm64 CGO_ENABLED=0 go build -o dist/aqilink-linux-arm64  ./cmd/aqilink
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o dist/aqilink-darwin-arm64 ./cmd/aqilink

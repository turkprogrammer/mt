.PHONY: build test lint fmt vet clean

# Переменные
BINARY = bin/mt
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE    ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS  = -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

# Сборка
build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/mt

# Тесты
test:
	go test ./... -v

# Тесты с race detector
test-race:
	go test -race ./... -v

# Тесты + покрытие
test-cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Benchmarks
bench:
	go test -bench=. -benchmem ./...

# Линтер
lint:
	golangci-lint run ./...

# Форматирование
fmt:
	gofmt -s -w .

# Проверка стиля
vet:
	go vet ./...

# Очистка
clean:
	rm -rf bin/ coverage.out coverage.html

# Полная проверка (перед коммитом)
check: fmt vet lint test-race

# Запуск
run: build
	./$(BINARY)

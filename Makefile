# Проект Promtok — система оформления заказа обуви.
# Управляющие цели для разработки и поставки.

.PHONY: build test vet tidy db-up db-down er clean

# Сборка desktop-приложения (окно приложения с встроенным UI и базой).
build:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w -H=windowsgui" -o bin/Promtok.exe ./cmd/desktop

# Тесты (включая race-детектор).
test:
	go test -race ./...

# Проверка кода статическим анализатором.
vet:
	go vet ./...

# Привязка зависимостей.
tidy:
	go mod tidy

# Запуск PostgreSQL через docker compose.
db-up:
	docker compose up -d

# Остановка PostgreSQL.
db-down:
	docker compose down

# Генерация ER-диаграммы в PDF.
er:
	python3 scripts/er_diagram.py

# Очистка сборок.
clean:
	rm -rf bin

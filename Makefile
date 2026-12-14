# Everyday commands. Run them from the repository root.
.PHONY: run test vet fmt build migrate-up migrate-down

# Start the API. PORT defaults to 8080 inside the program.
run:
	go run ./cmd/server

# Compile every package and run every test.
test:
	go test ./...

# Static checks the compiler does not cover (wrong format strings, copied locks, ...).
vet:
	go vet ./...

# Rewrite sources with the standard formatter.
fmt:
	gofmt -w .

# Produce bin/server. The directory is gitignored.
build:
	mkdir -p bin
	go build -o bin/server ./cmd/server

# Apply pending SQL migrations. DATABASE_URL must be set.
migrate-up:
	go run ./cmd/migrate up

# Roll back the most recent migration. DATABASE_URL must be set.
migrate-down:
	go run ./cmd/migrate down

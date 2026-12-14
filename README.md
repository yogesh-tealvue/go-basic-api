# Go Basic API

A small bookshelf API meant to be read. It stores books in PostgreSQL and exposes them over HTTP. Request handling uses the Go standard library (`net/http`, `encoding/json`). The database driver is [pgx](https://github.com/jackc/pgx), and schema changes are SQL files applied with [golang-migrate](https://github.com/golang-migrate/migrate).

Run it against your local Postgres, then call it with curl or the Postman collection in [`postman/`](postman/go-basic-api.postman_collection.json).

## Endpoints

| Method | Path | Success | When it fails |
| --- | --- | --- | --- |
| `GET` | `/health` | `200` `{"status":"ok"}` | |
| `GET` | `/books` | `200` JSON array (empty is `[]`) | |
| `POST` | `/books` | `201` and the stored book. `Location` is `/books/{id}` | `400` bad JSON or validation, `413` body over 1 MiB |
| `GET` | `/books/{id}` | `200` and the book | `404` unknown id |
| `PUT` | `/books/{id}` | `200` and the updated book | `400` bad JSON or validation, `404` unknown id |
| `DELETE` | `/books/{id}` | `204` with an empty body | `404` unknown id |

A path this server does not know (`GET /nope`) is a plain-text `404` from `net/http`. A known path with the wrong method (`POST /health`) is `405` with an `Allow` header. A missing book is JSON:

```json
{"error":"book not found"}
```

Every error this API writes itself uses that one field.

A stored book looks like this:

```json
{
  "id": "1",
  "title": "The Go Programming Language",
  "author": "Alan Donovan and Brian Kernighan",
  "year": 2015,
  "createdAt": "2026-12-14T07:30:00.123456Z",
  "updatedAt": "2026-12-14T07:30:00.123456Z"
}
```

`id`, `createdAt`, and `updatedAt` belong to the database. A client sends `title`, `author`, and `year`. `PUT` replaces all three; leave one out and the request is a `400`. `id` in JSON is the decimal form of the `BIGSERIAL` primary key (`"1"`, `"2"`, ...).

Rows stay in Postgres across restarts. Create the book again only when you have deleted it, or when you are pointed at an empty database.

## How a request moves

```
client
  -> logging middleware     one log line: method, path, status, duration
  -> ServeMux               matches "POST /books" (method + path)
  -> handler                decode JSON, validate, pick a status code
  -> Store interface        Postgres in the server, memory in unit tests
  -> JSON response
```

`POST /books` in that order:

1. `cmd/server/main.go` pings Postgres, applies pending migrations, builds the mux, and listens.
2. `internal/handlers/books.go` `create` calls `decodeBook`.
3. `internal/handlers/json.go` reads at most 1 MiB, refuses unknown fields and a second JSON value, then calls `NormalizeAndValidate`.
4. `internal/models/book.go` trims the strings and checks title, author, and year. A missing `year` arrives as `0`, because that is the zero value of `int`, and `0` is rejected.
5. `internal/store/postgres.go` `Create` runs `INSERT ... RETURNING` with `$1` placeholders. Postgres assigns the id.
6. The handler answers `201` with the book and a `Location` header.

Handlers depend on `store.Store`, not on pgx. `internal/store/memory.go` is the other implementation, used by the unit tests so `go test` does not need a database. Read `memory.go` first to see the behavior, then `postgres.go` to see the same methods as SQL.

## Folder structure

```
cmd/server/main.go             process entry: database, migrations, HTTP, shutdown
cmd/migrate/main.go            apply or roll back migrations without serving HTTP
migrations/                    versioned SQL (000001_create_books.up.sql / .down.sql)
internal/dbmigrate/            embeds those files and calls golang-migrate
internal/handlers/             HTTP adapters (talk to store.Store)
internal/middleware/logging.go request log line
internal/models/book.go        Book, the client JSON, validation
internal/store/store.go        the interface and ErrNotFound
internal/store/memory.go       in-memory store for unit tests
internal/store/postgres.go     pgxpool queries
postman/go-basic-api.postman_collection.json
Makefile                       run, test, vet, fmt, build, migrate-up, migrate-down
docker-compose.yml             optional Postgres if you do not already run one
```

`cmd/server` is the program you run. `internal/` is code only this module can import. The handlers know about HTTP. The store knows about SQL. The model knows what a valid book is.

## Go version

The module asks for **Go 1.27** (`go 1.27` in `go.mod`). The latest stable release as of December 2026 is **Go 1.27.5**. Any 1.27.x release is fine. Download it from [https://go.dev/dl/](https://go.dev/dl/).

```bash
go version
```

You want a line that starts with `go1.27`. The method-and-path patterns (`GET /books/{id}`) need at least Go 1.22; this repo asks for 1.27 so you are on the current standard library.

## Create the database in pgAdmin

1. Open pgAdmin and connect to your local PostgreSQL server.
2. Right-click **Databases**, then **Create**, then **Database**.
3. Set the database name to `go_basic_api` and save.
4. You do not create the `books` table yourself. The server creates it from `migrations/` the first time it starts.

The connection string this README uses matches a local server with user `postgres` and password `postgres`:

```text
postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable
```

`sslmode=disable` fits a Postgres on your own machine that is not set up for TLS. If your user or password differs, change those two parts. The password is the one you set for that login role in pgAdmin (Login/Group Roles).

If you do not have Postgres installed, `docker compose up -d` from this folder starts Postgres 16 with that user, password, and database, and publishes port 5432. Skip that if pgAdmin is already talking to a server on 5432.

## Run it from the terminal

From the repository root (the folder that contains `go.mod`):

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable'
go run ./cmd/server
```

Or, with `DATABASE_URL` already exported:

```bash
make run
```

The log lines are:

```text
database ready
listening on http://localhost:8080
```

If Postgres is stopped, or the database name is wrong, the process exits immediately and the message names the host and database. It does not print the password.

`PORT` overrides the default. The value is the port number:

```bash
PORT=9090 go run ./cmd/server
```

Ctrl+C starts a graceful shutdown: the server stops accepting new connections, finishes requests already in progress, closes the connection pool, and exits. A second Ctrl+C exits immediately. Each request adds a line such as `POST /books -> 201 (1.2ms)`.

`make build` writes `bin/server` (gitignored). `./bin/server` runs it the same way, and still reads `DATABASE_URL` from the environment. The migrations are compiled into the binary.

## Run it in GoLand

1. Install Go 1.27 or newer and install [GoLand](https://www.jetbrains.com/go/).
2. **File | Open** and choose this repository folder, the one that contains `go.mod`. Trust the project if GoLand asks.
3. If a banner asks for a GOROOT, set **Settings/Preferences | Go | GOROOT** to that Go installation. The dropdown can also download a Go SDK; pick the latest stable 1.27.x.
4. Open `cmd/server/main.go`. The green arrow in the gutter next to `func main` runs the package. GoLand saves a Go Build configuration for `github.com/yogesh-tealvue/go-basic-api/cmd/server`.
5. **Run | Edit Configurations…**, select that configuration, and open the **Environment** field. Add:
   - `DATABASE_URL` = `postgres://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable`
   - `PORT` = `8080` if you want it explicit. Leave `PORT` unset to use 8080.
6. The Run tool window shows `database ready` and `listening on http://localhost:8080`. The working directory can stay as the project root.
7. Stop with the stop button. GoLand sends an interrupt, and the process shuts down the same way Ctrl+C does in a terminal.

GoLand formats with gofmt. **Code | Reformat Code** matches what `gofmt -w .` does.

## See the rows in pgAdmin

1. Start the server, then send **4. Create book** from the Postman collection (or the curl `POST` below).
2. In pgAdmin, expand **Databases → go_basic_api → Schemas → public → Tables**.
3. If the tables are missing, right-click **Tables** and choose **Refresh**. You should see `books` and `schema_migrations`.
4. Right-click **books**, then **View/Edit Data**, then **All Rows**. The book you just created is a row. `id` is a number here; the API prints that same number as a string.
5. Right-click `schema_migrations` and view its rows. `version` is `1` after the first migration, and `dirty` is false.
6. Stop the server and start it again. View the rows once more. The book is still there, because it lives in Postgres.

## curl

With the server running on port 8080:

```bash
curl -sS localhost:8080/health

curl -sS -i -X POST localhost:8080/books \
  -H 'Content-Type: application/json' \
  -d '{"title":"The Go Programming Language","author":"Alan Donovan and Brian Kernighan","year":2015}'

curl -sS localhost:8080/books

curl -sS localhost:8080/books/1

curl -sS -X PUT localhost:8080/books/1 \
  -H 'Content-Type: application/json' \
  -d '{"title":"The Go Programming Language","author":"Alan A. A. Donovan and Brian W. Kernighan","year":2015}'

curl -sS -D - -o /dev/null -X DELETE localhost:8080/books/1

curl -sS -i localhost:8080/books/1

curl -sS -i -X POST localhost:8080/books \
  -H 'Content-Type: application/json' \
  -d '{"author":"Ada Lovelace","year":1843}'
```

The last call is a `400` with `{"error":"title is required"}`. On Windows, run `curl.exe` so you get curl itself (PowerShell aliases `curl` to `Invoke-WebRequest`).

After the `POST`, refresh the `books` grid in pgAdmin and the new row is there. Restart the server and `GET /books/1` still returns it, until you delete it.

## Postman

1. Start the server so `http://localhost:8080` answers.
2. In Postman, choose **Import** and select [`postman/go-basic-api.postman_collection.json`](postman/go-basic-api.postman_collection.json).
3. Open the collection **Go Basic API**. The **Variables** tab has `baseUrl` = `http://localhost:8080`. If you started the server with `PORT=9090`, change `baseUrl` to `http://localhost:9090`.
4. Send the requests from top to bottom, or open the collection and use **Run** (the Collection Runner). Each request has a test script that checks the status code.

What the sequence does:

| Request | What to expect |
| --- | --- |
| 1. Health | `200`, `status` is `ok` |
| 2. List books | `200` and a JSON array |
| 3. Create book (missing title) | `400`, `title is required`. Does not change `bookId` |
| 4. Create book | `201`. The test script saves `id` into the collection variable `bookId` |
| 5. Get book | `GET {{baseUrl}}/books/{{bookId}}` |
| 6. Update book | `PUT` the same id. The body replaces the author |
| 7. Delete book | `204` and an empty body |

After step 4, open the collection **Variables** tab and you will see `bookId` filled in. Get, update, and delete use `{{bookId}}`, so they hit the book you just created. Then view **books** in pgAdmin, as above. If get returns `404`, that id is not in the table. Send **4. Create book** again.

## How migrations work in Go

A migration is a schema change you can apply and undo. This project uses [golang-migrate](https://github.com/golang-migrate/migrate). The files live in [`migrations/`](migrations/):

| File | What it does |
| --- | --- |
| `000001_create_books.up.sql` | Creates the `books` table. The server runs this on the way **up**. |
| `000001_create_books.down.sql` | Drops that table. Run this to roll the change **back**. |

The number is the version. `000001` runs before `000002`. The name after the underscore is for humans. Each change is a pair: an up file and a down file with the same number.

golang-migrate creates a table called `schema_migrations` in the database (you will see it in pgAdmin next to `books`). It has two columns:

- `version` — the migration number currently applied ( `1` after `000001` )
- `dirty` — true when a migration failed in the middle. golang-migrate then refuses to continue until that is resolved, so it does not guess whether the half-applied SQL is in place.

The SQL is compiled into the server with `embed.FS` (`migrations/fs.go`). On startup, `internal/dbmigrate` asks golang-migrate for the current version and runs any up file that is not applied yet. A second start finds nothing pending and continues. That is why you can restart the process without thinking about the schema.

Apply or roll back without starting the API, from the repo root with `DATABASE_URL` set:

```bash
make migrate-up      # same as: go run ./cmd/migrate up
make migrate-down    # rolls back one migration (the latest one)
```

`down` runs one step, not every down file at once. Run it again to step back further.

To add a migration:

1. Add `migrations/000002_some_change.up.sql` and `migrations/000002_some_change.down.sql`. Use the next number. Leave `000001` as it is once it has been applied anywhere; a new file is the change.
2. Run `make migrate-up`, or restart the server. Both apply whatever is pending.
3. In pgAdmin, `schema_migrations.version` becomes `2`.

To roll back the latest change, run `make migrate-down`. That executes `000002_some_change.down.sql` and sets `version` back to `1`.

The official migrate CLI is the same engine, as a separate binary. Install the build that includes the pgx v5 driver, and use a `pgx5://` URL. golang-migrate picks the driver from the scheme, and that driver registers itself as `pgx5`. The server accepts the normal `postgres://` URL and rewrites the scheme itself; the CLI does not.

```bash
go install -tags 'pgx5' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
migrate -path migrations -database 'pgx5://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable' up
migrate -path migrations -database 'pgx5://postgres:postgres@localhost:5432/go_basic_api?sslmode=disable' down 1
```

`-path migrations` reads the SQL files from the folder. The server reads the copies embedded in the binary. Keep those two in sync by editing the files in `migrations/` and rebuilding.

## Tests

```bash
go test ./...
go test -race ./...
go vet ./...
gofmt -l .
```

`make test` and `make vet` run the first and third commands. `gofmt -l .` prints nothing when every file is already formatted.

`internal/handlers/handlers_test.go` drives the route table with `net/http/httptest` and the in-memory store: the CRUD sequence, validation, bad JSON, a too-large body, `404`, and `405`. `internal/store/memory_test.go` covers the map, including creates from many goroutines. Those tests do not open a database.

Postgres tests run only when `TEST_DATABASE_URL` is set. Create a second database in pgAdmin the same way (`go_basic_api_test`) so the tests can empty `books` without deleting the rows you are looking at in the app database.

```bash
export TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/go_basic_api_test?sslmode=disable'
go test -race ./...
```

`internal/store/postgres_test.go` migrates that database, checks CRUD and the HTTP handlers against it, and rolls the migration down and back up.

## When a request fails

| What you see | What it means |
| --- | --- |
| `DATABASE_URL is required` | The run configuration or the shell has no `DATABASE_URL`. |
| `cannot reach Postgres at localhost:5432/go_basic_api` | Postgres is stopped, or the host, port, or database name is wrong. |
| Connection refused on port 8080 | The server is not running, or `baseUrl` / curl is using a different port than `PORT`. |
| `404` `book not found` | That id is not a row in `books`. Create the book again. |
| `400` `title is required` (or author, or year) | The JSON is missing a field, or `year` is outside `1` through next calendar year. |
| `400` `unknown field ...` | The body includes something the server owns, such as `id`. |
| `listen: bind: address already in use` | Something else has 8080. Start with `PORT=8081` and point Postman at that port. |

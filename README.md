# Go Basic API

A small bookshelf API meant to be read. It stores books in memory and exposes them over HTTP with the Go standard library: `net/http`, `encoding/json`, and `sync.RWMutex`. There are no third-party modules.

Run it, then call it with curl or the Postman collection in [`postman/`](postman/go-basic-api.postman_collection.json).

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
  "createdAt": "2026-12-14T07:30:00.123456789Z",
  "updatedAt": "2026-12-14T07:30:00.123456789Z"
}
```

`id`, `createdAt`, and `updatedAt` belong to the server. A client sends `title`, `author`, and `year`. `PUT` replaces all three; leave one out and the request is a `400`.

Books live in the process. Restarting the server clears them and ids start at `"1"` again.

## How a request moves

```
client
  -> logging middleware     one log line: method, path, status, duration
  -> ServeMux               matches "POST /books" (method + path)
  -> handler                decode JSON, validate, pick a status code
  -> memory store           lock, update the map, unlock
  -> JSON response
```

`POST /books` in that order:

1. `cmd/server/main.go` builds the mux, wraps it in the logger, and listens.
2. `internal/handlers/books.go` `create` calls `decodeBook`.
3. `internal/handlers/json.go` reads at most 1 MiB, refuses unknown fields and a second JSON value, then calls `NormalizeAndValidate`.
4. `internal/models/book.go` trims the strings and checks title, author, and year. A missing `year` arrives as `0`, because that is the zero value of `int`, and `0` is rejected.
5. `internal/store/memory.go` `Create` takes the write lock, assigns the next id, and stores the book.
6. The handler answers `201` with the book and a `Location` header.

Read the files in that same order when you are learning the layout: `main.go`, `routes.go`, `books.go`, `json.go`, `book.go`, `memory.go`, `logging.go`.

## Folder structure

```
cmd/server/main.go             process entry: port, routes, Ctrl+C shutdown
internal/handlers/             HTTP adapters
  routes.go                    route table shared by the server and the tests
  books.go                     list, get, create, update, delete
  health.go                    GET /health
  json.go                      JSON encode/decode and the error shape
  handlers_test.go             httptest coverage of the routes
internal/middleware/logging.go request log line
internal/models/book.go        Book, the client JSON, validation
internal/store/memory.go       map guarded by sync.RWMutex
internal/store/memory_test.go  including a concurrent create test
postman/go-basic-api.postman_collection.json
Makefile                       run, test, vet, fmt, build
```

`cmd/server` is the program you run. `internal/` is code only this module can import, which keeps the HTTP helpers from turning into an accidental library. The handlers know about HTTP. The store knows about the map and the lock. The model knows what a valid book is.

## Go version

The module asks for **Go 1.27** (`go 1.27` in `go.mod`). The latest stable release as of December 2026 is **Go 1.27.5**. Any 1.27.x release is fine. Download it from [https://go.dev/dl/](https://go.dev/dl/).

```bash
go version
```

You want a line that starts with `go1.27`. The method-and-path patterns (`GET /books/{id}`) need at least Go 1.22; this repo asks for 1.27 so you are on the current standard library.

## Run it from the terminal

From the repository root (the folder that contains `go.mod`):

```bash
go run ./cmd/server
```

Or:

```bash
make run
```

The log line is:

```text
listening on http://localhost:8080
```

`PORT` overrides the default. The value is the port number:

```bash
PORT=9090 go run ./cmd/server
```

Ctrl+C starts a graceful shutdown: the server stops accepting new connections, finishes requests already in progress, and exits. A second Ctrl+C exits immediately. Each request adds a line such as `POST /books -> 201 (1.2ms)`.

`make build` writes `bin/server` (gitignored). `./bin/server` runs it the same way.

## Run it in GoLand

1. Install Go 1.27 or newer and install [GoLand](https://www.jetbrains.com/go/).
2. **File | Open** and choose this repository folder, the one that contains `go.mod`. Trust the project if GoLand asks.
3. If a banner asks for a GOROOT, set **Settings/Preferences | Go | GOROOT** to that Go installation. The dropdown can also download a Go SDK; pick the latest stable 1.27.x.
4. Open `cmd/server/main.go`. The green arrow in the gutter next to `func main` runs the package. GoLand saves a Go Build configuration for `github.com/yogesh-tealvue/go-basic-api/cmd/server`.
5. To set the port: **Run | Edit Configurations…**, select that configuration, and add `PORT=8080` under **Environment**. Leave it empty to use 8080.
6. The Run tool window shows `listening on http://localhost:8080`. The working directory can stay as the project root.
7. Stop with the stop button. GoLand sends an interrupt, and the process shuts down the same way Ctrl+C does in a terminal.

GoLand formats with gofmt. **Code | Reformat Code** matches what `gofmt -w .` does.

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

After step 4, open the collection **Variables** tab and you will see `bookId` filled in. Get, update, and delete use `{{bookId}}`, so they hit the book you just created. If get returns `404`, the server was restarted (memory was cleared) or step 4 has not been sent yet. Send **4. Create book** again.

## Tests

```bash
go test ./...
go test -race ./...
go vet ./...
gofmt -l .
```

`make test` and `make vet` run the first and third commands. `gofmt -l .` prints nothing when every file is already formatted.

`internal/handlers/handlers_test.go` drives the real route table with `net/http/httptest`: the CRUD sequence, validation, bad JSON, a too-large body, `404`, and `405`. `internal/store/memory_test.go` covers the map, including creates from many goroutines. `go test -race` checks those locks.

## When a request fails

| What you see | What it means |
| --- | --- |
| Connection refused | The server is not running, or `baseUrl` / curl is using a different port than `PORT`. |
| `404` `book not found` | That id is not in this process. Create the book again. |
| `400` `title is required` (or author, or year) | The JSON is missing a field, or `year` is outside `1` through next calendar year. |
| `400` `unknown field ...` | The body includes something the server owns, such as `id`. |
| `listen: bind: address already in use` | Something else has 8080. Start with `PORT=8081` and point Postman at that port. |

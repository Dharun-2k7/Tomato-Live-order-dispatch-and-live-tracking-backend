# Lesson 1 · From a Go process to a database-backed HTTP response

Start with a terminal, Go and Docker Desktop. The [README](../README.md) has the commands and expected responses. First predict which endpoint can work during a database outage. Then stop the database and test that prediction.

## Read the program in request order

1. **go.mod** names the module and pins dependencies. **go.sum** records checksums. A package groups related Go files. An exported name such as Load begins with a capital letter. The internal directory limits imports from other projects.
2. **cmd/api/main.go** is the entry point. Go calls main in package main. We put startup in run so deferred cleanup happens before log.Fatal exits. The common Go pattern `value, err := function()` declares two variables. An error equal to nil means success. Each early return handles a failure close to its source.
3. **internal/config/config.go** defines Config, a struct grouping settings. Load reads strings from the process environment, converts numbers and checks bounds. PORT is the port Render assigns. The pool limit prevents accidental connection growth. **config_test.go** temporarily changes settings with t.Setenv and checks defaults, overrides and rejected values.
4. **internal/database/postgres.go** creates a pool in Open. A pool lends reusable database connections to requests. `*DB` is a pointer to shared state. In `func (db *DB) Ready(...)`, db is the receiver, so callers use db.Ready. Creating a pool does not prove the database is reachable. Initialize retries startup work with increasing waits. An atomic boolean lets concurrent readers see migration completion safely. Ready actually queries PostGIS. Close releases the pool.
5. **migrations/embed.go** includes the SQL files in the binary at build time. **001_enable_postgis.sql** installs spatial functions for later rider searches. **internal/database/migrate.go** applies files alphabetically. A transaction is a group of changes committed together or rolled back together. A PostgreSQL advisory lock lets only one cooperating startup run this critical section at a time. If the filename is already recorded, the insert affects zero rows and we skip that file. Never edit an applied migration. Add the next numbered file and rebuild.
6. **internal/httpapi/router.go** creates a Gin router. Middleware runs around each request, adds an identifier and handles unexpected panics. Router accepts the function db.Ready as a parameter. This means a test can pass a simple substitute instead. fail builds the JSON error envelope. Gin matches method and path to a handler.
7. **internal/httpapi/health.go** writes the HTTP response. health answers immediately. readiness returns a handler that remembers the supplied check function. This is a closure. A context carries the request deadline and cancellation signal into PostgreSQL. defer cancel() frees the timer when the function returns. **health_test.go** uses httptest to simulate requests without opening a socket. It checks response fields, errors, deadlines and which handlers call the database.

## Why the server can do multiple things

The go keyword launches a lightweight concurrent task called a goroutine. One initializes the database while another runs the HTTP server. A channel carries the server result back to run. The select statement waits for either a server error or an operating system shutdown signal. Shutdown stops new requests and gives active ones time to finish. A goroutine disappears on process exit. Later, River will keep dispatch jobs in PostgreSQL so another process can recover them.

## Supporting files

* **.env.example** documents configuration. **.gitignore** keeps local credentials and build output outside Git. **.dockerignore** restricts the files entering Docker's build context.
* **Dockerfile** compiles in a Go image and copies only a static binary and trusted TLS certificates into a minimal non-root image. **docker-compose.yml** connects the API to a local database called db with a persistent volume.
* **render.yaml** requests one free Docker service. **.github/workflows/ci.yml** runs formatting, vet, race tests and the Compose outage exercise on Linux.
* **README.md** is the operating guide. **ARCHITECTURE.md** records decisions and constraints. **PROGRESS.md** tracks evidence. **AI_USAGE.md** records assistance. This lesson explains how those pieces fit together.

## Interview practice

| Question | Short answer |
|---|---|
| Why Go? | A compiled binary and goroutines make concurrent HTTP handling practical on limited hardware. Measure performance under load before making capacity claims. |
| What happens on GET /ready? | Gin runs middleware, selects the handler and checks migration state and PostGIS with a timeout. |
| Why separate packages? | Configuration, database behavior and HTTP responses can be changed and tested independently. |
| Why use a connection pool? | Reusing connections avoids repeated setup and caps concurrent database sessions. |
| Why PostGIS? | Its spatial types and indexes support later distance and radius queries. |
| Why version SQL? | Each environment can apply the same changes once in a known order. |
| What is a readiness failure? | The process can answer HTTP but a dependency is unavailable. |
| How does recovery work? | Startup retries migrations. After startup pgx replaces broken connections when a new query needs one. |
| Why use a timeout? | An unavailable database should not hold a request indefinitely. |
| Why bind to 0.0.0.0? | Render and Docker need to reach the application through the container's network interface. |
| What does a multi-stage build save? | The final image leaves out source code and the Go toolchain. |
| What does Ctrl+C do? | It cancels initialization, drains HTTP and closes the pool. |
| Can a goroutine survive Render sleeping? | No. Durable jobs and deadlines must live in PostgreSQL. |
| How can dispatch stay asynchronous? | A future handler will commit a queued job. A worker goroutine will consume it independently. |
| Can free hosting ensure a 30-second timeout job runs on time? | No. The acceptance transaction must also check the deadline using database time. |

**Practice exercise:** Draw the path from a browser to postgis_version(). Explain why the liveness path skips the pool. Compare the X-Request-ID header with the error body's request_id during an outage.

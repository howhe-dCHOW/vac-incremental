# vac-incremental

Incremental vacuum wrapper for SQLite files that have to shrink without a full
rewrite. The Go binary shells out to `sqlite3`, so the build stays cgo-free and
`go.mod` keeps an empty require block.

## Why

A delete-heavy table leaves free pages behind. `VACUUM` rewrites the entire
file; `PRAGMA incremental_vacuum(N)` releases at most N pages and can run
between requests. This tool wraps that pass and reports what changed.

## Behaviour

- Reads `PRAGMA page_count` and `PRAGMA freelist_count` before and after.
- Runs one `PRAGMA incremental_vacuum(N)` pass, with N bounded to 1..100000.
- Prints a single summary line, or a JSON report when `--json` is set.
- `--ping URL` posts a JSON-RPC `web3_clientVersion` request afterwards so you
  can confirm the endpoint served by the database still answers.
- `--timeout` bounds both the sqlite3 call and the ping (default 10s).
- Exit codes: 0 on success, 1 when sqlite3 or the ping fails, 2 on usage errors.

## Usage

```
go build -o vac .
./vac app.db --pages 200
```

```
$ ./vac app.db --pages 200
app.db: 512 -> 480 pages, 32 reclaimed, freelist 40 -> 8
```

```
$ ./vac app.db --pages 200 --json --ping http://127.0.0.1:8545
{
  "database": "app.db",
  "before": { "page_count": 512, "freelist_count": 40 },
  "after": { "page_count": 480, "freelist_count": 8 }
}
```

## Caveats

- `sqlite3` must be on PATH; no driver is linked into the binary.
- Incremental vacuum only returns pages when `auto_vacuum` is incremental;
  check it with `PRAGMA auto_vacuum` before trusting the reclaimed count.
- The tool never opens the file itself, so WAL checkpoints stay the caller's job.

## Tests

```
go test ./...
```

# bookmarks: a read-later service on MX Echo v7.2.1

A small JSON API that a real service could start from. It shows the parts of MX Echo working together:

- **`code.jonnify.com/mx-echo/v7`**: routing (including a compound path segment, `/bookmarks/{id}.{format:md|url}`), the `Recover` and `RequestLogger` middleware, RFC 9457 problem details for every error (`ProblemDetailsHTTPErrorHandler`), and a graceful stop through `StartConfig`.
- **`code.jonnify.com/mx-echo/ownerstore/v7`**: the bookmarks live in one SQLite file (durability class D2) under Ecd IDs. Revisions give optimistic concurrency, and one process owns the file at a time.
- **`code.jonnify.com/mx-echo/middleware/ratemem/v7`**: a token bucket per client IP limits writes (`POST`, `PUT`) through `middleware.RateLimiter(ratemem.NewWithConfig(...))`; a denied write is a 429 problem, and reads are not limited.
- **`code.jonnify.com/mx-echo/v7/reqid`**: Ecd IDs of kind `itm` for bookmarks and `sto` for the store (the `mxe` rows of the kind registry), minted by a detached minter.

It is its own module and requires the **published** releases (`v7.2.1` of the three modules) with no `replace`. A green build and test here is a consumer's check of the release.

## Run

```sh
go run . -addr 127.0.0.1:8080 -db bookmarks.db -write-rate 5 -write-burst 10
```

```sh
curl -si -X POST localhost:8080/bookmarks -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/blog/","title":"The Go Blog","tags":["go","reading"]}'
curl -s  localhost:8080/bookmarks/<id>
curl -s  localhost:8080/bookmarks/<id>.md
curl -si -X PUT localhost:8080/bookmarks/<id> -H 'If-Match: "1"' -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/blog/","title":"The Go Blog (read)","tags":["go"]}'
curl -s 'localhost:8080/bookmarks?tag=go&limit=50'
```

## API

| Request | Answer |
|---|---|
| `POST /bookmarks` `{url, title?, tags?}` | 201 with the bookmark, `ETag: "1"` and `Location`; 400 for a URL that is not absolute http(s), an unknown field, a title over 200 bytes or a bad tag |
| `GET /bookmarks/{id}` | 200 with `ETag`; 404 for an unknown id; 400 for a string that is not an Ecd ID |
| `PUT /bookmarks/{id}` with `If-Match` | 200 at the next revision; 428 without `If-Match`; 412 when the revision moved, naming the current one; 404 for an unknown id |
| `GET /bookmarks/{id}.md`, `GET /bookmarks/{id}.url` | 200 with the bookmark as a Markdown link or an Internet shortcut, as an attachment named after the id; any other suffix is read as part of the id (400) |
| `GET /bookmarks?limit=&after=&tag=` | 200 `{items, next}` in creation order (an Ecd ID leads with its time); `next` is the `after` of the following page |
| any write over the client's budget | 429 (`-write-rate` per second, `-write-burst` at once, per client IP) |
| `GET /healthz` | 200 with the store's position; 503 when the store cannot answer |

Errors are `application/problem+json`. A write the store answers `unknown` (the commit may or may not have completed) is a 503 that tells the client to read the bookmark back.

## Check

```sh
go vet ./... && go test ./...
```

The tests run on a real store file: the round trip, every 400, 404 and the malformed id, 428 and 412 with no overwrite, paging and the tag filter, the store after a restart, with a second owner refused, and the write limit: 429 past the burst, nothing written, reads open, another client unaffected.

# ecd

The MX Echo v7 development checkout has three ECD packages in the root module. The `ecd/` directory itself has no Go package.

| Package | Use |
| --- | --- |
| [`ecd/problem`](problem/doc.go) | Describe application errors with the ECD problem catalogue. |
| [`ecd/problem/echoadapter`](problem/echoadapter/doc.go) | Turn those problems into Echo responses. |
| [`ecd/redact`](redact/redact.go) | Choose which fields remain readable and verify stored digests after key rotation. |

The other paths in `ecd/paths.tsv` are planned. The audit package and the separate examples module are still pending.

## Store a classified field

Import `code.jonnify.com/mx-echo/v7/ecd/redact` in this checkout. From the repository root, run the
[rotation example](redact/example_test.go) with Go 1.27.4.

```sh
GOWORK=off go test -count=1 -run '^ExampleStoreProjector_Matches$' ./ecd/redact
```

`NewKeyring` copies the keys. Put the active key first and retain earlier keys by ID. Pass
`StorePolicy{}` and the ring to `NewStoreProjector`. Its `Store` method keeps `Public` and `Identifier` text unchanged.
It stores a 64-character HMAC-SHA256 hex digest for `SensitiveIP` and only the first eight characters for
`SensitiveDigest8`. The short form can collide. Use it only for display.

Save the returned `Stored` value with its tenant and context. To check a candidate after rotation, call
`Matches` with that record, a `Value` of the same class and the original tenant and context.
If any class uses HMAC, construction without keys fails unless you set `AllowMaskFallback`.
That option changes HMAC fields to `Mask` when keys are absent, leaving `Text` and `KeyID` empty.
Keep request URI sanitization and credential masking separate from this storage policy.

## The one table of import paths

`ecd/paths.tsv` is tab separated, with a header and one row for each of the 32 import paths that the ECD documentation
(M) uses:

| Column | Meaning |
|---|---|
| `m_path` | the path M writes, `echo.jonnify.com/ecd/<pkg>` (a path no module provides) |
| `path` | the import path to use in this repository |
| `module` | the Go module that holds the package |
| `folder` | the folder of the package, relative to the repository root |

Rows are sorted by `m_path`. `quota/redisstore` is named `quota/valkeystore` here.

## The module rule

A package leaves the root module when it brings a third-party requirement that the root does not need, and nothing in the
root imports it. Such a package is a nested module:

- its path is `code.jonnify.com/mx-echo/<folder>/v7` (for example `code.jonnify.com/mx-echo/ecd/audit/auditpg/v7` in
  `ecd/audit/auditpg/`), and its tag is `<folder>/v7.1.N`;
- its `go.mod` requires `code.jonnify.com/mx-echo/v7` at the current `Version`, or at the pseudo-version above it that `rows/lockstep.sh` accepts, as `ownerstore` and `middleware/ratemem` do, and replaces it with the relative path to
  the root (`../../..` from a folder three levels deep);
- `rows/lockstep.sh` lists it, and `mx.yml` has its five jobs (lint, vet, race, tidy and mod).

Every other package is a root package at `code.jonnify.com/mx-echo/v7/ecd/<pkg>`. A root package never imports a nested
module, and the root package `echo` never imports anything below `ecd/`. A sub-package of a nested module, such as
`stripeadmin` in `quotastripe`, belongs to that module.

## The licence

ECD is MIT, copyright Jonnify. Every Go file under `ecd/` starts with two lines, in this order, which are M's order with ECD's licence and holder:

```
// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
```

`ecd/LICENSE` holds the MIT notice for ECD. The root `LICENSE` is Jonnify's MIT licence for the framework; `NOTICE.txt` keeps LabStack's notice for the portions derived from Echo.

## The rows that hold this

`sh rows/ecd-layout.sh` checks the table, a nested module made from its row, the import rule, the header and the consumers.
It never writes in the tree; every violating case runs on a copy.

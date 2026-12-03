# ecd

`ecd/` holds MX Echo ECD. It has no Go package of its own: every ECD package lives in a folder below it, and the packages are
added one story at a time. Today `ecd/problem` and `ecd/problem/echoadapter` exist; every other row of the table is data
until its story lands.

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

- its path is `github.com/fiberfx/mx-echo/<folder>/v7` (for example `github.com/fiberfx/mx-echo/ecd/audit/auditpg/v7` in
  `ecd/audit/auditpg/`), and its tag is `<folder>/v7.1.N`;
- its `go.mod` requires `github.com/fiberfx/mx-echo/v7` at the current `Version` and replaces it with the relative path to
  the root (`../../..` from a folder three levels deep);
- `rows/lockstep.sh` lists it, and `mx.yml` has its five jobs (lint, vet, race, tidy and mod).

Every other package is a root package at `github.com/fiberfx/mx-echo/v7/ecd/<pkg>`. A root package never imports a nested
module, and the root package `echo` never imports anything below `ecd/`. A sub-package of a nested module, such as
`stripeadmin` in `quotastripe`, belongs to that module.

## The licence

ECD is MIT, copyright Jonnify. Every Go file under `ecd/` starts with two lines, in this order, which are M's order with ECD's licence and holder:

```
// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
```

`ecd/LICENSE` holds the MIT notice for ECD. The root `LICENSE` is upstream Echo's notice for the framework and stays as it is.

## The rows that hold this

`sh rows/ecd-layout.sh` checks the table, a nested module made from its row, the import rule, the header and the consumers.
It never writes in the tree; every violating case runs on a copy.

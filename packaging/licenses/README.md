# License override register

`overrides.json` is an intentionally small, reviewed exception list for
dependencies whose upstream license metadata cannot be read from the locked
source. Keys use `go:<module>@<version>` or `npm:<name>@<version>`; a shorter
module/package key is allowed only when it is unambiguous. Values are SPDX
license expressions. An explicit `NOASSERTION` value is permitted only when
the release owner has documented why the upstream source could not establish
a license and has accepted that residual risk.

The release SBOM generator fails on an unlisted `NOASSERTION` dependency when
`--require-licenses` is enabled. Every override is therefore part of the
reviewed release input and is copied into the generated notices context.

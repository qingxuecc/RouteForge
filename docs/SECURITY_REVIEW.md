# RouteForge Security Review Record

Review date: 2026-09-06 11:38 Asia/Shanghai
Source revision: `33e0b79d2f464f0d1bef27d36a27077dfd010871` (working tree contains
the uncommitted M6–M14 changes)
Toolchain: Go 1.26.8, Node v24.20.0, npm 11.19.0, Python 3.13.5, GnuPG
2.4.7, GNU tar 1.35, dpkg-deb 1.22.22

## Scope

This review covers the Go daemon, Vue build, Debian maintainer scripts,
offline maintenance utilities, release metadata, dependency inventory and
artifact signing. It is a local baseline review; it is not a third-party
penetration test.

## Required evidence

| Check | Evidence | Result |
| --- | --- | --- |
| Go formatting, tests, race and vet | `scripts/security-check.sh` output, including schema 1→9 migration | PASS |
| Go vulnerability scan | Pinned `govulncheck` output | BLOCKED: scanner is not installed in this offline workspace |
| npm high-severity audit | Locked production dependency audit | BLOCKED: registry request denied by sandbox; no advisory result claimed |
| Secret and unsafe-operation scan | Repository scan output | PASS |
| Front-end type, unit, build and browser tests | vue-tsc, Vitest (8 tests), Vite and Playwright (7 scenarios) | PASS |
| License and SBOM review | `scripts/license-check.sh`; SPDX 2.3 with 292 unique logical packages and stable Go/npm checksums | PASS |
| Reproducible artifacts | `scripts/test-m54-release.sh`, fixed `SOURCE_DATE_EPOCH=1760000000` | PASS |
| Signature verification | Temporary GPG key; wrong-key and tamper cases | PASS |
| Debian package contents and lifecycle | `scripts/test-m51-packaging.sh` (non-root dpkg-root) | PASS |

## Review checklist

- [x] ChangeSet remains the only host-network mutation path.
- [x] RouteForge does not flush global nftables state or modify Docker tables.
- [x] Database maintenance requires an exclusive lock and private paths.
- [x] Existing audit and diagnostic paths redact tokens and credentials.
- [x] Generated SBOM and manifests contain dependency/artifact metadata only; no token, database content, or private key material.
- [x] Release signing consumes an externally supplied keyring only.
- [x] Execute all locally available automated release checks and record tool versions.
- [x] Record and review the 15 explicit Go license overrides; no unlisted `NOASSERTION` dependency is accepted.

## Residual risk acceptance

The signed test release used a temporary fingerprint only to exercise the
workflow; production publication must provide the external keyring and its
full fingerprint. `govulncheck` and npm audit remain release-owner gates and
must be rerun where their databases are reachable; this review records no
advisory as “clean” when the scanner was unavailable. No third-party
penetration test, full Debian VM/PID1 lifecycle test, or root-user tamper
resistance is claimed by M5.4.

## Second-stage delta review (2026-09-06)

The M6–M14 development slice adds the singleton administrator account,
modular dual-theme Web UI, LAN/Guest segments, encrypted WireGuard and PPPoE
secrets, IPv6 PD/RA, managed multi-WAN routing, CAKE/IFB QoS and bounded
in-memory metrics. Schema migrations 2–8 are transactional, schema 1 upgrades
directly to the current schema, and future schemas continue to be rejected.

- Account passwords use Argon2id PHC strings with 64 MiB memory, three
  iterations, parallelism two, a 16-byte salt and 32-byte result.
- Fresh packages no longer create a bootstrap token; an upgrade preserves an
  existing token as inert compatibility data.
- Guest forwarding defaults to WAN-only. RouteForge still writes only its own
  nftables tables and uses an IPv4-only NAT table, so NAT66 is not introduced.
- WireGuard private keys and PSKs are purpose-bound encrypted values. The API
  exposes configuration state only; generated client secrets are returned once
  with `Cache-Control: no-store`.
- WireGuard client fields and PPPoE credentials reject control-character
  injection before configuration rendering. Database backups record the
  network-secret key ID and reject a missing or mismatched key during restore.
- Offline `rotate-secret-key` re-encrypts every WireGuard and PPPoE secret in
  one database transaction, requires the daemon lock and preserves the old key
  on failure.
- WAN health and IPv6 PD controllers consume only a pending applied ChangeSet
  or the latest confirmed frozen configuration; uncommitted drafts cannot
  mutate the host asynchronously.
- Routing, nftables, qdisc and IFB cleanup is restricted to RouteForge-owned
  protocol IDs, table/mark slots, aliases and tables. Global nftables flushes
  and replacement of foreign qdiscs remain prohibited.
- Metrics are memory-only, bounded to 64 MiB, served to authenticated clients,
  with Prometheus exposed on a separate loopback listener by default.
- The SBOM generator de-duplicates repeated npm installation paths by logical
  name/version and rejects any remaining duplicate SPDX package identifier.

Local Go tests, race tests, vet, front-end type/build/unit tests, browser shell
tests, license checks, non-root Debian lifecycle tests, and two reproducible
temporary-key signed release builds passed for this slice. Wrong key, tampered
artifact, missing artifact and fingerprint mismatch cases were rejected.

Real NetworkManager VLAN, WireGuard, IPv6 PD/RA, PPPoE, multi-WAN and CAKE
namespace exercises remain RC integration gates and must not be reported as
complete until they run on a suitable Linux host. `govulncheck` and npm audit
also remain online release-owner gates. No production signing key or formal
`1.0.0-rc.1` release was used during this local review.

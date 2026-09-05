# M5.4 Security Review Record

Review date: 2026-09-05 14:48 Asia/Shanghai
Source revision: `a3785c87e54df892d482e376d4055c862e03c027` (working tree contains
the uncommitted M5.1–M5.4 changes)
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
| Go formatting, tests, race and vet | `scripts/security-check.sh` output | PASS |
| Go vulnerability scan | Pinned `govulncheck` output | BLOCKED: scanner is not installed in this offline workspace |
| npm high-severity audit | Locked production dependency audit | BLOCKED: registry request denied by sandbox; no advisory result claimed |
| Secret and unsafe-operation scan | Repository scan output | PASS |
| License and SBOM review | `scripts/license-check.sh`; SPDX 2.3 with 178 packages and stable Go/npm checksums | PASS |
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

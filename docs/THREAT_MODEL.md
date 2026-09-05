# RouteForge Threat Model

## Assets

- Host connectivity, routing, firewall and DHCP/DNS state.
- SQLite configuration, ChangeSet snapshots, sessions and audit history.
- Administrator credentials, recoverable network secrets and release keys.
- Integrity and provenance of embedded Web assets and Debian packages.

## Trust boundaries

1. The unauthenticated Web/API listener is an attacker-controlled input
   boundary until a management session is established.
2. NetworkManager, nftables, dnsmasq, Docker and systemd are external
   controllers. RouteForge must use explicit ownership boundaries and must
   not treat their text output as trusted configuration.
3. The filesystem and root account protect the database, runtime lock,
   generated network files and signing keyring.
4. Release consumers trust a separately distributed GPG public key and must
   verify the complete artifact set before installation.

## Main threats and controls

| Threat | Control |
| --- | --- |
| Remote admin session theft or CSRF | HttpOnly/SameSite cookies, double-submit CSRF, HTTPS requirement, short liveness lease, session-bound confirmation |
| Network lockout or partial host mutation | ChangeSet freeze, pre-change snapshots, ordered participants, health checks, confirmation deadline and reverse rollback |
| Cross-owner firewall damage | RouteForge-only nftables tables; no global flush; Docker resources remain read-only |
| Corrupt or malicious offline state | Exclusive lock, private permissions, manifest hash/metadata checks, SQLite integrity/foreign-key checks and atomic restore |
| Dependency or artifact substitution | Locked Go/npm dependencies, SPDX SBOM, reproducible metadata, GPG detached signatures and independent verification |
| Secret disclosure through logs or outputs | Redaction, write-only secret fields, private backups, no private key in release output, and repository secret scanning |

## Residual risk

M5.4 does not provide third-party penetration testing, full VM/PID1 testing,
TPM-backed key storage, or protection from a malicious root user. These limits
must remain visible in release notes and deployment documentation.

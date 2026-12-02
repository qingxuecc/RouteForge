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
| First-setup takeover | Loopback-only default setup CIDRs, explicit trusted-proxy CIDRs, atomic singleton account creation and audit |
| Password guessing or username discovery | Argon2id with fixed parameters, equivalent unknown-account work and source/account rate limiting |
| Remote admin session theft or CSRF | HttpOnly/SameSite cookies, double-submit CSRF, HTTPS requirement, 30-minute idle and 12-hour absolute expiry, session-bound confirmation |
| Network lockout or partial host mutation | ChangeSet freeze, pre-change snapshots, ordered participants, health checks, confirmation deadline and reverse rollback |
| Cross-owner firewall damage | RouteForge-only nftables tables; no global flush; Docker resources remain read-only |
| Corrupt or malicious offline state | Exclusive lock, private permissions, manifest hash/metadata checks, SQLite integrity/foreign-key checks and atomic restore |
| Dependency or artifact substitution | Locked Go/npm dependencies, SPDX SBOM, reproducible metadata, GPG detached signatures and independent verification |
| Secret disclosure through logs or outputs | Redaction, write-only secret fields, XChaCha20-Poly1305 at rest, private backups, no private key in release output, and repository secret scanning |
| Guest lateral movement | Per-segment firewall boundaries; Guest may reach WAN plus router DHCP/DNS/required ICMP only |
| WireGuard key loss or substitution | Root-only external master key, purpose-bound authenticated encryption, backup key-ID matching, no private-key read API |
| Draft configuration affecting runtime controllers | WAN and IPv6 controllers consume only a pending-confirmation or last-confirmed frozen ChangeSet and pause during apply/rollback |
| Multi-WAN route/qdisc ownership collision | Reserved deterministic route slots, protocol tagging, dedicated IFB aliases, external-object preflight refusal and snapshot restoration |
| Existing bridge takeover damages connectivity | Fresh sysfs/NetworkManager discovery, server-issued takeover authorization, atomic reverse modelling, keyfile path/mode validation, ChangeSet snapshot and active-profile restoration |

## Residual risk

The trusted setup CIDR can contain another user able to race initial account
creation; operators should keep the default loopback policy or tightly scope the
CIDR. The project does not yet provide third-party penetration testing,
full VM/PID1 testing, TPM-backed key storage, or protection from a malicious
root user. These limits must remain visible in release notes and deployment
documentation.

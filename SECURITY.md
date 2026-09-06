# RouteForge Security Policy

## Supported releases

Security fixes are prioritized for the latest signed Beta release and the
current development branch. Local alpha packages are evaluation artifacts;
their SHA-256 files do not establish publisher identity.

## Reporting a vulnerability

Do not open a public issue for an undisclosed vulnerability. Contact the
maintainers through the private security channel configured for the release,
including the affected version, reproduction steps, impact, and a safe
contact method. Do not include real router credentials, databases, private
keys, or network captures containing personal data.

## Security boundaries

RouteForge is a root network control plane. Every host mutation must remain
inside a validated ChangeSet with a persisted snapshot, health check,
confirmation window, rollback path, and structured audit event. The daemon
owns only its NetworkManager profiles, nftables tables, dnsmasq include, and
sysctl drop-in; it must not flush global nftables state or modify Docker-owned
resources.

The management API should remain on loopback or a protected management LAN.
Non-loopback deployment requires HTTPS and secure cookies. Passwords are
stored only as Argon2id PHC hashes. First-time setup is restricted to explicitly
trusted source CIDRs, and forwarded addresses are accepted only from trusted
proxies. Sessions have both idle and absolute expiry, login failures are rate
limited, and password changes revoke all sessions. Recoverable network
credentials use the separately managed root-only XChaCha20-Poly1305 secret
store. Logs, backups, SBOMs, and release manifests must not contain plaintext
credentials or private signing keys.

The network secret master key at `/etc/routeforge/secret.key` must be mode
`0600`, backed up separately, and restored only to the same administrative
trust domain. RouteForge database backups contain encrypted network secrets and
record the required key identifier, but never contain the master key itself.
Offline rotation writes a separate exclusive key file before atomically
re-encrypting all WireGuard and PPPoE rows; operators must retain the old key
until the new-key backup has been verified.

## Release security

Signed releases use an externally injected GPG keyring. The private key never
enters the repository or build output. Consumers should verify the published
public-key fingerprint, detached signatures, manifest hashes, and SPDX 2.3
SBOM before installation.

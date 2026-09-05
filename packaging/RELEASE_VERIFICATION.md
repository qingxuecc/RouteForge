# Release verification

Signed Beta packages are distributed together with the release directory's
SPDX 2.3 SBOM, `manifest.json`, detached `.asc` signatures and
`routeforge-release-key.asc`. Verify the complete directory before installing:

```sh
./scripts/verify-release.sh <release-dir> <release-dir>/routeforge-release-key.asc
```

The Debian package carries this procedure and the static license documents.
The release-specific SBOM remains beside the package because the manifest
contains the Debian package's final digest; embedding it in the package would
create a circular digest.

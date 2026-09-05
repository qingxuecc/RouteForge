# Repository Guidelines

## Project Structure & Module Organization

RouteForge is a Go control plane with a Vue/TypeScript UI. The daemon entry point is `cmd/routeforged/`. Backend packages live under `internal/`: HTTP in `api`, GORM persistence in `store`, workflows in `service`, and Linux integrations in `backend`. The frontend is under `web/src`; release builds embed generated assets. Unit tests sit beside packages. Cross-package suites are in `test/packaging` and `test/vm`; operator material lives in `packaging/`.

## Build, Test, and Development Commands

- `go test ./...` runs the normal Go unit and integration-safe tests.
- `go test -race ./...` checks concurrent code for data races.
- `go vet ./...` performs Go static analysis.
- `go run ./cmd/routeforged ...` starts the backend without embedded assets.
- `cd web && npm ci && npm run dev` starts the Vite development server.
- `cd web && npm run check` type-checks Vue and TypeScript sources.
- `./scripts/build.sh` creates the embedded binary, archive, and checksums. Override tools with `GO_BIN` or `NPM_BIN`.
- `VERSION=0.5.0~dev1 ./scripts/build-deb.sh` creates an experimental Debian package.
- `./scripts/test-m51-packaging.sh` builds test packages and runs packaging lifecycle checks.
- `./scripts/license-check.sh` enforces reviewed SPDX license metadata; `./scripts/test-m54-release.sh` exercises reproducible signing with temporary keys.
- `ROUTEFORGE_SIGNING_KEY=<fingerprint> SOURCE_DATE_EPOCH=<unix> ./scripts/release.sh` creates a signed Beta directory; verify it with `./scripts/verify-release.sh`.

## Coding Style & Naming Conventions

Format Go with `gofmt` and accept its tab indentation. Use short lowercase packages, `PascalCase` exported identifiers, and `camelCase` locals. Split files by responsibility; keep platform code in files such as `lock_linux.go`. Vue components use `PascalCase.vue`; composables use `useThing.ts`. Do not edit generated `web/dist` or `build/` artifacts.

## Testing Guidelines

Use Go's `testing` package, name tests `TestBehavior`, and favor table-driven cases. Every behavior change needs focused package tests; Linux application, recovery, or packaging changes should update the relevant suite under `test/`. Exercise regressions and failure cleanup. VM lifecycle scripts are optional, not a release gate.

## Commit & Pull Request Guidelines

History uses Conventional Commit-style subjects, such as `feat: complete M4 Docker-aware firewall`. Use an imperative summary (`feat:`, `fix:`, `test:`, `docs:`, or `refactor:`) and cohesive commits. Pull requests must describe behavior, risks, tests, and packaging or migration impact. Link issues and add screenshots for UI changes. Never commit tokens, databases, keys, or release artifacts.

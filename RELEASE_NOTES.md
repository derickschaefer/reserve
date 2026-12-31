# RESERVE v1.2.3

**Status:** Published release notes

RESERVE v1.2.3 refines analysis output, begins the API authentication evolution,
and modernizes the runtime toolchain from Go 1.27.1 to Go 1.27.5.

## Added

- Repeatable `reserve analyze summary --exclude FIELD` flags for omitting
  presentation columns without removing observations or changing calculations.
- Exclusion support across table, JSON, JSONL, `--by-series`, and rolling
  summary output.
- An active API decision register for authentication, FRED-key validation,
  token lifecycle, authorization, and Cloudflare rollout.

## Security and Runtime Modernization

With this release, we’ve upgraded the underlying Go toolchain from **1.27.1 to
1.27.5**, incorporating four cumulative maintenance and security releases. This
brings additional security hardening, networking reliability improvements, and
runtime stability fixes to the CLI while maintaining backward compatibility.

This upgrade reflects our ongoing commitment to shipping secure, reliable, and
actively maintained open-source software.

## Documentation

- Historical and superseded Markdown files are organized under `docs/archive/`.
- The v1.2.3 API decision register identifies the decisions required before
  authentication implementation begins.
- Workflow and analysis documentation now reflects the v1.2.3 development
  boundary.

## User-facing scope

- Individual enthusiasts can continue using RESERVE locally without email
  enrollment, a FRED API key, or a RESERVE API account.
- The API roadmap is intended to support broader structured use by educators,
  home schoolers, economics influencers, and groups without changing the local,
  pipe-friendly workflow for individual users.

## Known Limitations

- Email enrollment, FRED-key validation, RESERVE token issuance, secure token
  storage, and authenticated API enforcement remain design-stage work.
- Remote workflow installation, publishing, private repositories, and remote
  execution remain outside this release.

## Verification

- `make test` must pass before release.
- `go test ./...` must pass before release.
- `make build` must produce a binary reporting `reserve v1.2.3`.
- `./reserve version` must report Go `go1.27.5` in the release environment.
- The release build and checksum/signing workflow must complete successfully.

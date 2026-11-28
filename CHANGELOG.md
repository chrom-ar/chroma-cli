# Changelog

What changed in each release of `chroma`, for the people who use it.

## Unreleased

`chroma` replaces the `hkr` CLI too.

- `hkr <command>` is now `chroma hkr <command>`, with the same flags,
  output and exit codes (4 for `scans follow`). `chroma login` gets an
  HKr token when the organization has HKr on, and `chroma whoami` shows
  it, with *setup changes* when the token has them.
- When one product fails, `chroma login`, `logout` and `whoami` still
  do the others, warn which failed and what to do, and exit 1. A
  product the organization doesn't have on is skipped without being
  contacted; one that doesn't sign in through auth yet says so, and that
  its token variable works meanwhile.
- A command whose token was revoked in the product's settings is run
  again with a token from the sign-in only when nothing it sent had gone
  through, so a renewal never repeats a change (a second scan, say).
- HKr's terms: an admin of the organization accepts them once, in the
  web app; chroma says so and where (exit 3), and never accepts them.
- `CHROMA_LANG`, `CHROMA_DEBUG` and `CHROMA_NO_UPDATE_NOTIFIER` replace
  their `HKR_` versions; `HKR_URL`, `HKR_TOKEN` and `HKR_ORG` stay.
- Nothing is read from the `hkr` CLI: sign in again.

## 0.1.0

`chroma` replaces the `collector` CLI.

- `chroma login` signs in once at auth.chrom.ar, then gets each product's
  token; a product command without one gets it by itself. `chroma
  logout` revokes the tokens and ends the sign-in; `chroma whoami` shows
  each product.
- `collector <command>` is now `chroma collector <command>`, with the same
  flags, output and exit codes.
- The project file is `.chroma.toml`, with Collector's settings in its
  `[collector]` table.
- `CHROMA_LANG`, `CHROMA_DEBUG`, `CHROMA_NO_UPDATE_NOTIFIER` and
  `CHROMA_INSTALL_DIR` replace their `COLLECTOR_` versions; Collector's
  own variables (`COLLECTOR_TOKEN`, `COLLECTOR_DSN`…) stay.
- Nothing is read from the `collector` CLI: sign in again.

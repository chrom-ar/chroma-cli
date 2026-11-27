# Changelog

What changed in each release of `chroma`, for the people who use it.

## Unreleased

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

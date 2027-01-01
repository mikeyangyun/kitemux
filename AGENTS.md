# KiteMux development

- Discuss changes with the maintainer in Chinese. Write repository documentation, UI copy
  and code comments in English.
- Work on `main` in small, independently testable commits. Push directly to `origin/main`
  when the maintainer has authorized delivery. Keep unrelated local work out of commits.
- Read [README.md](README.md) for development commands and [the architecture notes](docs/architecture.md)
  for runtime boundaries. Keep the web client and API on the same origin in the bundled build.
- Use `gofmt` for Go changes. Run `make install` after dependency changes and
  `make check build` before delivering integrated changes.
- Never commit credentials, terminal recordings, private host details or generated build output.
  Use temporary directories and synthetic data for connection tests. Report which scenarios ran.
- Keep reconnect, start and stop separate. A failed probe must not launch a second process.
- Update the relevant Markdown guides with behavior or architecture changes. Record important
  decisions and their trade-offs in [docs/adr](docs/adr) and link them from [docs](docs/README.md).

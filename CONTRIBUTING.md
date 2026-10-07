# Contributing to MeowSTT

Thank you for contributing to **MeowSTT**!

## Code Guidelines

- **Go standard style**: Always run `go fmt ./...` before submitting a PR.
- **Static analysis**: Ensure `go vet ./...` reports zero warnings.
- **Tests**: Write unit and integration tests. Verify with `go test ./...`.
- **Zero Panic Guarantee**: Never allow unhandled panics on malformed network frames or untrusted input.
- **Modular Architecture**:
  - Keep protocols decoupled in `pkg/protocol/`.
  - Keep transports decoupled in `pkg/transport/`.
  - Never introduce UI dependencies into the core engine.
  - Never log credentials, keys, or passwords.

## Submitting Pull Requests

1. Fork the repository.
2. Create your branch (`git checkout -b feature/my-feature`).
3. Commit your changes (`git commit -m "feat: add feature"`).
4. Push to branch (`git push origin feature/my-feature`).
5. Open a Pull Request.

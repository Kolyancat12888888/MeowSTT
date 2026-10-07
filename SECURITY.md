# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 1.x     | :white_check_mark: |

## Reporting a Vulnerability

If you discover a security vulnerability within **MeowSTT**, please DO NOT create a public issue.

Instead, please send an advisory email directly to the project maintainers or open a Private Vulnerability Advisory on GitHub.

### Security Principles in MeowSTT

- Standard vetted cryptography only (X25519, HKDF-SHA256, AES-GCM, ChaCha20-Poly1305).
- Zero leaks of user tokens, keys, and credentials in log outputs.
- Memory safety and rate limits to prevent denial of service (DoS).
- Protection against malformed packets without panics.

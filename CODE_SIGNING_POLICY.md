# Code Signing Policy

Free code signing provided by [SignPath.io](https://signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

## Committers and Reviewers
- **Authors & Maintainers:** `ChamiduDev` ([@ChamiduDev](https://github.com/ChamiduDev))

## Signing Rules
- Only tagged releases built from the official `ChamiduDev/Argon-Download-Manager` repository via GitHub Actions (`.github/workflows/release.yml`) are submitted for signing.
- Pull request builds and untagged commits are never signed.
- Checksums (`win-sha256.txt`) are generated strictly after signing so they match the signed artifacts.

## Privacy Policy
This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.
# Reporting security issues

[简体中文](SECURITY.md) | **English**

Keep details of unauthorized outbound requests, cross-project reads, path escapes, approval bypasses and other security issues out of public issues and pull requests.

1. If private reporting is enabled, use [Report a vulnerability](https://github.com/sanm00/dayKnow/security/advisories/new). If unavailable, open an issue requesting a private contact channel only. Hold details until a maintainer responds.
2. Privately provide the version or commit, platform, impact, expected and observed behavior and a minimal reproduction using synthetic notes. Redact paths, credentials and note contents. Never attach a personal library or full logs.
3. Revoke and rotate any exposed key with the provider immediately. Disabling `remote.enabled` stops future use but cannot retract sent data.

Maintainers should verify reports privately and coordinate fixes and disclosure. Identify affected versions to help scope a fix.

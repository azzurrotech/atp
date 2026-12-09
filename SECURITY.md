# Security Policy

**Project:** atp — Azzurro Technology Ports  
**Maintainer:** Azzurro Technology Inc.

## Supported versions

| Version | Supported |
|---|---|
| Latest release (`main`) | ✅ Yes |
| Anything older than the latest release | ❌ No (upgrade first) |

atp is a small, stdlib-only Go program; there are no transitive dependencies to audit.

## Reporting a vulnerability

We take security seriously. If you believe you have found a security issue in atp, please report it responsibly:

1. **Preferred:** open a private report via GitHub Security Advisories on [`azzurrotech/atp`](https://github.com/azzurrotech/atp) (repository → *Security* tab → *Report a vulnerability*). This keeps the issue private until a fix is available.
2. **Alternative:** email `security@azzurrotech.example` with a clear description of the issue, affected version(s), and reproduction steps.

Please **do not** open public issues for security vulnerabilities.

## Response policy

- Acknowledgement: within **3 business days** of report receipt.
- Triage decision (accepted / out-of-scope / duplicate): within **7 calendar days**.
- Fix or mitigation target: **14 calendar days** for confirmed, in-scope issues on supported versions; we will communicate a timeline if more time is needed.
- Once fixed, we will release a patch version and credit the reporter (optionally anonymous) in the release notes.

## Scope & out-of-scope

In scope: anything reachable through atp's HTTP interface or its configuration handling — redirect validation, allowlist bypasses, path traversal, header injection, denial of service via crafted requests, unsafe config parsing.

Out of scope (report separately as regular issues): the host OS, other services on your machine, browser-level issues, and deployment misconfigurations that atp explicitly documents as operator responsibilities (e.g., binding `listen` to a public interface without an upstream firewall).

## Design notes for researchers

- Only ports listed in `security.allowed_ports` (or derived from `services`) can be redirected to; the target scheme is fixed to `http` and the host to `target_host`, which is validated as a bare hostname.
- Redirects to atp's own listen port are refused (loop protection).
- The UI ships no inline scripts or styles, so the CSP forbids `'unsafe-inline'`; all assets are embedded in the binary.

# NexHound 🐾

**A lightweight, modular Linux security and network diagnostics toolkit by ACM BIT Mesra.**

NexHound brings practical system diagnostics, network troubleshooting, privacy checks, and authorized security-testing utilities into one small, easy-to-use command-line application.

Built for students, developers, system administrators, and security learners, NexHound prioritizes simplicity, portability, transparent behavior, and a contributor-friendly codebase.

> **Status: early development.** The Go CLI supports `help`, `version`, local `system info`, and local `network interfaces`. Other diagnostic commands and background service support remain planned.

## Principles

- **Lightweight:** no Docker, database server, Node.js, or heavyweight runtime required.
- **Easy to install:** build or download a single Go binary.
- **Linux-first:** support common Linux distributions and document platform assumptions.
- **Modular:** small, focused, testable utilities.
- **Privacy-first:** no covert tracking, permission bypass, or silent report upload.
- **Safe by default:** sensitive operations require explicit scope and confirmation.
- **Contributor-friendly:** approachable issues, useful docs, tests, and focused pull requests.

## Current commands

| Command | Status | Purpose |
|---|---|---|
| `nexhound help` | Available | Show usage |
| `nexhound version` | Available | Show version and runtime platform |
| `nexhound system info` | Available | Show OS, architecture, Go runtime, and logical CPU count from local runtime sources |
| `nexhound network interfaces` | Available | List local network interfaces, operational state/flags, and IPv4/IPv6 addresses without elevated privileges |

System information is read-only and does not include usernames, hostnames, serial numbers, home-directory paths, network requests, or telemetry. Interface inspection is also local and read-only; assigned interface addresses do **not** prove Internet reachability (for example, loopback, link-local, private, or unrouted interfaces can still hold addresses). See [command design](docs/COMMANDS.md) for status and safety notes.

## Planned capabilities

- Network connectivity checks
- DNS, HTTP, TLS, and certificate diagnostics
- Public-IP lookup and optional approximate IP geolocation
- Local service and port inventory on the current machine or explicitly authorized systems
- Browser geolocation demonstrations with explicit disclosure and browser permission
- Safe local webhook/request-inspection utilities
- JSON and human-readable reports
- Optional embedded local dashboard
- Background service management, logs, and clean shutdown

## Technology direction

- **Core:** Go, using the standard library first
- **CLI:** start small; consider Cobra only if it solves a clear problem
- **Terminal UI:** optional; not a core dependency
- **Storage:** none by default; SQLite only if persistence is justified
- **Dashboard:** optional embedded HTML/CSS/JavaScript served by Go
- **Tests:** Go's built-in testing package
- **CI:** GitHub Actions for formatting, tests, vet, and builds
- **Background service:** optional `systemd --user` integration after foreground behavior is reliable

Core use must not require Node.js, Docker, an external database, root privileges, or a running dashboard.

## Quick start

**No global Go installation needed** on Linux or macOS. Review the installer first, then run:

```sh
curl -fsSL https://raw.githubusercontent.com/acm-bitmesra/NexHound/main/install.sh | sh
```

The installer uses Go 1.24+ if available; otherwise it downloads and verifies an isolated toolchain in your user cache, then installs only the `nexhound` binary under `~/.local/bin`. It does not use `sudo`.

See the [installation guide](docs/INSTALLATION.md) for review-first setup, supported platforms, PATH troubleshooting, and uninstall instructions. For future local web UI sharing, see [remote access and tunnels](docs/REMOTE_ACCESS.md). Tunnelling is not part of installation.

For contributor development, install Go 1.24+ and Git, then:

```sh
git clone https://github.com/acm-bitmesra/NexHound.git
cd NexHound
go test ./...
go vet ./...
go build -o nexhound ./cmd/nexhound
./nexhound help
./nexhound system info
./nexhound network interfaces
```

Available commands are listed above; planned features are tracked in [ROADMAP.md](ROADMAP.md).

## Project context and contribution

Start with [AGENTS.md](AGENTS.md) for coding-agent instructions and [docs/PROJECT_CONTEXT.md](docs/PROJECT_CONTEXT.md) for the concise project source of truth.

Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.

- [Roadmap](ROADMAP.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Development guide](docs/DEVELOPMENT.md)
- [Command design and status](docs/COMMANDS.md)
- [Engineering principles](docs/PRINCIPLES.md)
- [Threat model](docs/THREAT_MODEL.md)
- [Security policy](SECURITY.md)
- [Privacy policy](PRIVACY.md)
- [Code of conduct](CODE_OF_CONDUCT.md)
- [Release plan](docs/RELEASES.md)
- [License](LICENSE)

## Security and privacy boundaries

NexHound is for education, troubleshooting, and authorized security work. It must not secretly collect location/device information, bypass browser permissions, install persistence without consent, or target systems without authorization.

IP geolocation is approximate and must never be described as GPS. Network features must disclose destinations, use timeouts, bound responses, and make sensitive actions explicit.

## Community

Built collaboratively by the ACM BIT Mesra community. Contributions are welcome from students and other developers who care about responsible security engineering, simple Linux tooling, and maintainable open source.

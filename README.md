# Beeper CLI and Server for Nix

This flake packages the prebuilt Linux binaries for x86_64 and aarch64.
The two packages can be installed independently.

Run the CLI without cloning this repository. Use `nix run github:hooreique/bpr`
or pass arguments after `--` to check the version.

```sh
nix run github:hooreique/bpr -- --version
```

| Flake output | Executable | Upstream |
| --- | --- | --- |
| `default`, `beeper-cli` | `beeper` | [CLI releases](https://github.com/beeper/cli/releases) |
| `beeper-server` | `beeper-server` | [Stable server feed for Linux x64](https://api.beeper.com/desktop/update-feed.json?bundleID=com.automattic.beeper.server&platform=linux&channel=stable&arch=x64) |

## Run headless

[한국어 시작 가이드](getting-started.md)에서 준비물, CLI 0.6.6 로그인 오류 해결법, 기기 인증과 카카오톡 대화 조회 방법을 확인할 수 있습니다.

From the repository root, put both programs on PATH and tell the CLI which
server to start. Omit `--install` to avoid downloading another server.

```sh
nix shell .# .#beeper-server
export BEEPER_SERVER_BIN="$(command -v beeper-server)"
beeper setup --server --email you@example.com
```

Replace the example address with your Beeper email. The server runs in the
background. To stop it, run `beeper targets stop server`. Set
`BEEPER_SERVER_BIN` again in new shells before starting or restarting it.

To run the server directly in the foreground, use
`nix run .#beeper-server -- --host=127.0.0.1 --port=23373`.
Even `--help` starts the server in version 4.3.446.

## Updating the binaries

Use the CLI release's `binaries.json` for the archive SHA-256 hashes.
For the server, query the stable feed above with both `arch=x64` and
`arch=arm64` and use the base64 SHA-512 values. Update the corresponding
version and hashes in `flake.nix`.

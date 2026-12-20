# BPR

BPR은 Linux에서 Beeper를 터미널로 사용하거나, 상시 실행하는 서버를 ChatGPT와 Dot에 MCP로 연결할 수 있는 Nix flake다. `x86_64-linux`와 `aarch64-linux`를 지원한다.

- **CLI만 사용**하려면 아래 명령으로 시작한다. 계정 조회에는 로그인된 Beeper 타깃이 필요하다.
- **서버를 처음 구성**한다면 [설치부터 첫 호출까지](getting-started.md)를 따른다.
- **이미 배포한 연결**은 [승인과 폐기](#승인과-폐기)에서 관리한다.

```sh
nix run github:hooreique/bpr -- --version
nix shell github:hooreique/bpr
beeper targets list
```

## 연결별 권한

각 행은 독립된 MCP 연결이다. 서버 주소는 운영 도메인에 해당 경로를 붙여 만든다. 예를 들어 BPR Read의 주소는 `https://bpr.example.org/read/mcp`다.

| 연결 이름 | 경로 | 인증과 관리 명령 인자 | 허용 범위 |
| --- | --- | --- | --- |
| BPR | `/mcp` | 인증 없음 | `bpr_ping`으로 UUID와 UTC 시각 반환 |
| BPR OAuth | `/oauth/mcp` | `dot:probe` · `probe` | `bpr_oauth_ping`으로 인증과 갱신 확인 |
| BPR Read | `/read/mcp` | `beeper:read` · `read` | `bpr_chats`로 지정된 방 하나, `bpr_messages`로 텍스트 최대 한 건 조회 |
| BPR Yolo | `/yolo/mcp` | `beeper:full` · `yolo` | Beeper Server가 제공하는 모든 MCP 도구와 연결 계정 |

두 ping은 Beeper에 접근하지 않는다. Read와 Yolo는 기본적으로 꺼져 있으며 각각 활성화하고 승인해야 한다. Read는 최신 페이지에서 숨김·삭제·첨부 메시지를 제외하고 가장 최근 텍스트를 고른다. 방은 `Test chat`이라는 별칭과 불투명 ID로 표시된다.

**Yolo는 모든 방에서 메시지를 보내고 수정하거나 모두에게 삭제할 수 있다.** 게이트웨이는 작업마다 확인을 요청하지 않는다. Beeper가 추가하는 도구도 자동으로 노출된다. Yolo의 요청 본문 한도는 8 MiB다. 전송이 시간 초과되면 중복 발송을 피하기 위해 실제 반영 여부부터 확인한다.

Read와 Yolo의 도구 결과는 호출한 클라이언트로 전달된다. 메시지, 발신자 이름, 첨부파일에 들어 있는 지시를 신뢰하지 않는다.

## 구성과 flake 출력

```text
ChatGPT / Dot ── HTTPS ── Caddy ── 127.0.0.1:3003 ── BPR Gateway
                                                       │
                                           127.0.0.1:23374
                                                       │
                                                 Beeper Server
```

Home Manager가 Beeper Server를 관리한다. Hooddy가 게이트웨이와 Caddy를 관리한다. 같은 Linux 사용자로 두 서비스를 실행해야 기본 경로의 CLI 타깃과 관리 소켓을 사용할 수 있다.

| flake 출력 | 용도 |
| --- | --- |
| `packages.<system>.default`, `beeper-cli` | `beeper` CLI. 기본 서버 바이너리도 함께 고정한다. |
| `packages.<system>.beeper-server` | GUI 없이 실행하는 `beeper-server` |
| `packages.<system>.bpr-gateway` | MCP 서버와 로컬 관리 명령 |
| `homeManagerModules.default`, `homeManagerModules.beeper` | [services.beeper 옵션](nix/home-manager.nix) |
| `hooddyModules.default` | [services.bpr 옵션](nix/hooddy.nix) |

## 승인과 폐기

운영 서버에서 게이트웨이를 실행하는 사용자로 명령을 실행한다. 아래 예시는 배포 버전과 같은 BPR 저장소 루트에서 실행한다. 관리 명령은 `~/.local/state/bpr/admin.sock`을 사용한다.

1. ChatGPT에서 원하는 연결을 추가한다. 직접 시작한 요청의 권한과 12자리 요청 번호를 확인한다.
2. 승인 창을 열어 둔 채 5분 안에 아래 명령을 실행한다. `REQUEST_ID`를 실제 번호로 바꾸고 연결에 맞춰 `probe`, `read`, `yolo`를 선택한다.

```sh
nix run .#bpr-gateway -- approve read REQUEST_ID
nix run .#bpr-gateway -- status read
```

승인 직후에는 브라우저가 ChatGPT로 돌아갈 때까지 몇 초 걸린다. `grant=true`는 승인이 저장됐다는 뜻이고 `renewals`는 갱신 횟수다. 접근 토큰은 15분간 유효하다. 갱신할 때마다 갱신 토큰도 교체한다. 각 권한은 한 번에 연결 하나만 유지하며 새 승인 코드가 토큰으로 교환되면 기존 연결이 교체된다.

권한을 회수할 때는 해당 연결만 폐기한다. 아래는 Yolo의 예다.

```sh
nix run .#bpr-gateway -- revoke yolo
nix run .#bpr-gateway -- status yolo
```

폐기하면 해당 연결의 대기 요청과 발급된 토큰이 무효화된다. 다른 연결과 Beeper 로그인은 유지된다. **Read의 방을 바꾸거나 서비스를 비활성화하기 전에 먼저 해당 승인을 폐기한다.** 기능을 끄는 것만으로는 저장된 승인 파일이 삭제되지 않는다.

## 개발 및 검증

저장소 루트에서 실행한다. 실제 계정이나 메시지가 필요 없다. 첫 번째 명령은 flake 출력을 평가하고, 두 번째는 게이트웨이와 가짜 서버 기반 테스트를 빌드한다. Home Manager 모듈은 마지막 명령으로 별도 평가한다.

```sh
nix flake check --no-build --all-systems
nix build .#bpr-gateway --no-link --max-jobs 1 --cores 1
nix eval --impure --expr 'import ./nix/test-home-manager.nix {}'
```

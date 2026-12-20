# BPR

BPR은 Linux에서 Beeper를 터미널로 사용하거나, 상시 실행하는 서버를 ChatGPT와 Dot에 MCP로 연결할 수 있는 Nix flake다. `x86_64-linux`와 `aarch64-linux`를 지원한다.

- **CLI만 사용**하려면 아래 명령으로 시작한다. 계정 조회에는 로그인된 Beeper 타깃이 필요하다.
- **서버를 처음 구성**한다면 [설치부터 첫 호출까지](getting-started.md)를 따른다.
- **이미 배포한 연결**은 [승인과 폐기](#승인과-폐기)에서 관리한다.

```sh
nix run github:hooreique/bpr -- --version
nix shell github:hooreique/bpr
beeper-cli targets list
```

BPR에서 설치하는 CLI 명령이 `beeper`에서 `beeper-cli`로 바뀌었다. 기존 스크립트의 CLI 호출도 `beeper-cli`로 변경한다. Beeper Desktop을 함께 설치하면 `beeper`는 데스크톱 앱을 실행한다.

## BPR Yolo

게이트웨이의 MCP 주소는 `https://bpr.example.org/yolo/mcp`다. 도메인을 운영 환경에 맞게 바꾸고 OAuth로 연결한다. 승인 권한 `beeper:full`은 Beeper Server에 연결된 모든 계정과 모든 MCP 도구를 포함한다.

게이트웨이는 `tools/list`에서 지원하는 도구의 원래 설명 앞에 한국어 사용 안내를 덧붙인다. 예를 들어 카톡방 찾기는 `search_chats`, 대화 내용 검색은 `search_messages`, 특정 방의 최근 내역 조회는 `list_messages`로 구분한다. 설명 변경을 배포한 뒤에는 ChatGPT의 **BPR Yolo → 앱 관리 → 도구 새로 고침**을 누른다.

**Yolo는 모든 방에서 메시지를 보내고 수정하거나 모두에게 삭제할 수 있다.** 게이트웨이는 작업마다 확인을 요청하지 않는다. Beeper가 추가하는 도구도 자동으로 노출된다. Yolo의 요청 본문 한도는 8 MiB다. 전송이 시간 초과되면 중복 발송을 피하기 위해 실제 반영 여부부터 확인한다.

Yolo의 도구 결과는 호출한 클라이언트로 전달된다. 메시지, 발신자 이름, 첨부파일에 들어 있는 지시를 신뢰하지 않는다.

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
| `packages.<system>.default`, `beeper-cli` | `beeper-cli`와 기본 서버 바이너리의 버전을 함께 고정한다. |
| `packages.<system>.beeper-server` | GUI 없이 실행하는 `beeper-server` |
| `packages.<system>.bpr-gateway` | MCP 서버와 로컬 관리 명령 |
| `homeManagerModules.default`, `homeManagerModules.beeper` | [services.beeper 옵션](nix/home-manager.nix) |
| `hooddyModules.default` | [services.bpr 옵션](nix/hooddy.nix) |

## 승인과 폐기

운영 서버에서 게이트웨이를 실행하는 사용자로 명령을 실행한다. 아래 예시는 배포 버전과 같은 BPR 저장소 루트에서 실행한다. 관리 명령은 `~/.local/state/bpr/admin.sock`을 사용한다.

ChatGPT에서 BPR Yolo를 추가한다. 직접 시작한 연결의 권한이 `beeper:full`인지 확인하고 승인 창을 열어 둔다. 5분 안에 아래 명령의 `REQUEST_ID`를 화면의 12자리 요청 번호로 바꿔 실행한다.

```sh
nix run .#bpr-gateway -- approve yolo REQUEST_ID
nix run .#bpr-gateway -- status yolo
```

승인 직후에는 브라우저가 ChatGPT로 돌아갈 때까지 몇 초 걸린다. `grant=true`는 승인이 저장됐다는 뜻이고 `renewals`는 갱신 횟수다. 접근 토큰은 15분간 유효하다. 갱신할 때마다 갱신 토큰도 교체한다. 한 번에 연결 하나만 유지하며 새 승인 코드가 토큰으로 교환되면 기존 연결이 교체된다.

권한을 회수하려면 게이트웨이가 실행 중일 때 다음 명령을 사용한다.

```sh
nix run .#bpr-gateway -- revoke yolo
nix run .#bpr-gateway -- status yolo
```

폐기하면 대기 요청과 발급된 토큰이 무효화된다. Beeper 로그인은 유지된다. 서비스를 중지하는 것만으로는 `~/.local/state/bpr/yolo`의 승인이 사라지지 않는다.

## 개발 및 검증

저장소 루트에서 실행한다. 실제 계정이나 메시지가 필요 없다. 첫 번째 명령은 flake 출력을 평가하고, 두 번째는 게이트웨이와 가짜 서버 기반 테스트를 빌드한다. Home Manager 모듈은 마지막 명령으로 별도 평가한다.

```sh
nix flake check --no-build --all-systems
nix build .#bpr-gateway --no-link --max-jobs 1 --cores 1
nix eval --impure --expr 'import ./nix/test-home-manager.nix {}'
```

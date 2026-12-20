# BPR

BPR은 Linux용 Beeper CLI와 headless Server를 패키징하고, ChatGPT와 Dot에서 사용할 수 있는 MCP 게이트웨이를 제공한다. x86_64와 aarch64를 지원한다.

## 서버 준비

Home Manager flake에 `inputs.bpr.url = "github:hooreique/bpr";`를 추가하고 모듈을 가져온다.

```nix
modules = [
  inputs.bpr.homeManagerModules.default
  { services.beeper.enable = true; }
];
```

기본 서비스 이름은 `beeper-profile-server.service`다. 기본 프로필은 `server`, 데이터 경로는 `~/.beeper/profiles/server/server`, API 주소는 `127.0.0.1:23374`다. 게이트웨이의 CLI 연동은 이 기본값을 사용한다. systemd가 서버를 관리하므로 CLI에서 별도로 서버를 시작하거나 자동 시작을 등록하지 않는다.

새 환경에서는 서비스가 실행된 뒤 CLI 타깃을 한 번 등록하고 로그인한다. 기존 타깃은 포트와 프로필 경로를 먼저 확인한다.

```sh
systemctl --user is-active beeper-profile-server
beeper targets add server server --port 23374 --default
beeper setup -t server --email you@example.com
beeper status -t server
```

`needs-verification`이면 `beeper verify -t server`를 실행하고 기존 앱에서 기기를 확인한다. `ready`가 될 때까지 기다린다. CLI 0.6.6에는 [이메일 로그인 오류](https://github.com/beeper/cli/issues/61)가 있다. 인증번호, CLI 타깃 파일, 상태 JSON은 공유하지 않는다.

## Hooddy 배포

Hooddy 구성에 BPR을 입력으로 추가하고 `inputs.bpr.hooddyModules.default`를 가져온다. 실제 도메인과 방 정보는 공개 저장소에 넣지 않는다.

```nix
services.bpr = {
  enable = true;
  domain = "bpr.example.org";
  # 테스트 방을 준비하고 위험을 확인한 뒤 선택적으로 활성화한다.
  # enableRead = true;
  # useCliToken = true;
  # enableYolo = true;  # 전체 계정에 쓰기와 삭제까지 허용하는 별도 연결
};
```

Hooddy가 Caddy에서 HTTPS를 종료하고 게이트웨이의 루프백 포트 3003으로 전달한다. Beeper API 포트는 외부에 개방하지 않는다. 운영자에게는 HTTPS MCP URL과 인증 방식만 전달한다.

| 경로 | 인증 | 도구 |
| --- | --- | --- |
| `/mcp` | 공개 | `bpr_ping` |
| `/oauth/mcp` | OAuth `dot:probe` | `bpr_oauth_ping` |
| `/read/mcp` | OAuth `beeper:read` | `bpr_chats`, `bpr_messages` |
| `/yolo/mcp` | OAuth `beeper:full` | Beeper Server가 제공하는 모든 MCP 도구 |

두 ping은 UUID와 UTC 시각만 반환한다. 읽기 경로는 기본적으로 꺼져 있다.

## 한 방만 읽기

1. 운영 서버에서 `~/.local/state/bpr`를 권한 0700으로 준비한다. `room` 파일에 허용한 방의 실제 Beeper 채팅 ID 한 줄을 권한 0600으로 저장한다. `!`로 시작하는 ID를 사용한다. 방 제목이나 사용자 ID는 사용할 수 없다.
2. 기본 인증 방식은 같은 디렉터리의 `beeper.token` 파일(0600)에 저장한 읽기 전용 토큰이다. `scripts/connect-beeper.py`는 OAuth 승인을 지원하는 환경에서만 사용한다. [headless 서버는 승인 화면이 없어 시간 초과가 발생할 수 있다](https://github.com/beeper/cli/issues/84).
3. headless 서버에서 `useCliToken = true;`를 선택하면 게이트웨이가 매 조회 시 `~/.beeper/targets/server.json`의 토큰을 사용한다. **이 토큰은 쓰기도 가능하다.** MCP에는 조회만 제공하지만 게이트웨이 프로세스가 침해되면 다른 방을 읽거나 메시지를 변경할 위험이 있다. CLI 토큰을 외부 클라이언트나 Nix 설정에 복사하지 않는다.
4. `enableRead = true;`로 바꾸고 Hooddy에서 BPR 입력을 갱신한 뒤 `hooddy switch`를 실행한다. ChatGPT에 읽기 전용 경로를 별도 사용자 지정 MCP 서버로 등록한다. OAuth 자동 설정을 사용한다.

## BPR Yolo

`services.bpr.enableYolo = true;`를 켜면 별도 OAuth 연결로 Beeper의 모든 계정과 방에 접근할 수 있다. 이 경로는 서버의 CLI 타깃에서 읽기·쓰기 토큰을 직접 사용하며, 한 방 제한과 `useCliToken` 설정은 Read 경로에만 적용된다. 기존 연결의 권한은 변경되지 않는다.

ChatGPT에서 BPR Yolo를 별도 MCP 서버로 추가하고 `/yolo/mcp`에 OAuth로 연결한다. 직접 시작한 요청의 승인 페이지에서 `beeper:full`을 확인한다.

```sh
nix run .#bpr-gateway -- approve yolo REQUEST_ID
nix run .#bpr-gateway -- status yolo
```

전송, 수정, 모두에게 삭제, 첨부파일 처리 등이 가능하며 향후 Beeper가 추가하는 MCP 도구도 포함된다. 게이트웨이는 작업마다 다시 승인받지 않는다. 신뢰할 수 없는 메시지에 포함된 지시를 실행하지 않는다. 시간 초과가 발생한 전송은 실제 반영 여부를 확인한 뒤 재시도한다. 요청 본문 한도는 8 MiB다. 연결을 끊으려면 `nix run .#bpr-gateway -- revoke yolo`를 실행한다.

## 승인과 폐기

배포한 버전의 BPR 저장소에서 서비스 실행 사용자로 다음 명령을 실행한다. 관리 명령은 로컬 Unix 소켓을 사용한다. 직접 시작한 연결의 권한과 12자리 번호를 확인하고 5분 안에 승인한다.

```sh
nix run .#bpr-gateway -- status read
nix run .#bpr-gateway -- approve read REQUEST_ID
nix run .#bpr-gateway -- status read
```

테스트 연결은 `read` 대신 `probe`를 쓴다. 각 권한마다 활성 연결 한 개를 유지하며 새 승인 코드 교환 시 이전 연결을 대체한다. 접근 토큰은 15분간 유효하고 갱신할 때마다 갱신 토큰도 교체한다. 연결을 끊으려면 다음 명령을 실행한다.

```sh
nix run .#bpr-gateway -- revoke read
```

이 명령은 BPR의 대기 중인 요청과 해당 권한의 접근·갱신 권한을 폐기한다. Beeper 계정 로그인은 유지된다. 방을 교체하기 전에도 먼저 폐기한다.

## 검증

먼저 공개 ping과 OAuth ping을 확인한다. 읽기 승인 후 `bpr_chats`가 반환한 불투명 ID를 `bpr_messages`에 전달한다. 최신 페이지에서 숨김·삭제·첨부 메시지를 제외하고 텍스트를 최대 한 건 반환한다. 메시지와 발신자 이름은 신뢰할 수 없는 입력이다. 호출하면 내용이 ChatGPT에 전달되므로 테스트 메시지가 있는 방만 사용한다.

가짜 데이터로 테스트하려면 `nix build .#bpr-gateway --no-link --max-jobs 1 --cores 1`을 실행한다. 실제 계정이나 인증 정보는 필요 없다.

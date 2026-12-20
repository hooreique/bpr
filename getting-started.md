# BPR 설치부터 첫 호출까지

Linux 서버에서 Home Manager로 Beeper를 실행하고 [Hooddy](https://github.com/hooreique/hooddy)로 MCP 게이트웨이를 배포한다. 서버에 Nix flakes와 systemd 사용자 세션이 필요하다. Beeper 계정과 새 기기를 승인할 기존 앱도 준비한다.

Beeper가 이미 `ready` 상태라면 [게이트웨이 배포](#3-게이트웨이-배포)부터 진행한다. 공개 ping과 OAuth ping만 확인할 때는 Beeper가 필요 없다.

## 1. Home Manager로 서버 실행

Home Manager flake의 입력과 `homeManagerConfiguration`의 모듈 목록에 다음 항목을 추가한다. 예시는 `outputs = inputs: …` 형식이며 기존 모듈은 유지한다.

```nix
inputs.bpr.url = "github:hooreique/bpr";
```

```nix
modules = [
  inputs.bpr.homeManagerModules.default
  { services.beeper.enable = true; }
];
```

기존 방식으로 Home Manager 설정을 적용한다. 독립형 Home Manager에서 구성 이름이 사용자 이름과 같다면 다음 예시를 쓸 수 있다.

```sh
cd ~/.config/home-manager
nix flake lock
home-manager switch --flake ".#$USER"
systemctl --user is-active beeper-profile-server
loginctl show-user "$USER" -p Linger
```

`active`가 나와야 한다. 로그아웃 후에도 실행하고 부팅 시 자동으로 시작하려면 `Linger=yes`가 필요하다. 꺼져 있다면 권한이 있는 계정으로 `loginctl enable-linger "$USER"`를 실행한다.

기본 프로필은 `server`, 데이터 경로는 `~/.beeper/profiles/server/server`, API는 `127.0.0.1:23374`다. 게이트웨이는 이 루프백 주소를 사용한다. **Beeper 포트를 공유기나 Caddy로 외부에 공개하지 않는다.**

## 2. CLI 등록과 기기 인증

`beeper targets list`로 먼저 확인한다. `server` 타깃이 없을 때만 다음 명령을 한 번 실행한다. 다른 기본 타깃을 유지하려면 `--default`를 생략한다.

```sh
beeper targets add server server --port 23374 --default
```

이미 실행 중인 타깃을 지정해 로그인한다. 이메일 주소를 바꾸고 인증번호는 터미널에만 입력한다. Home Manager가 서버를 관리하므로 `beeper setup --server`나 `beeper targets enable server`를 함께 실행하지 않는다.

```sh
beeper setup -t server --email you@example.com
beeper status -t server
```

| 상태 | 다음 작업 |
| --- | --- |
| `initializing`, `needs-first-sync` | 잠시 기다린 뒤 상태를 다시 확인한다. |
| `needs-verification` | `beeper verify -t server`를 실행하고 기존 앱과 이모지 또는 숫자가 일치하는지 확인한 뒤 승인한다. |
| `ready` | `beeper bridges list -t server`로 원하는 네트워크의 연결 상태를 확인한다. |

이미 연결된 Cloud 계정은 다시 추가할 필요가 없다. CLI 타깃 파일과 상태 JSON에는 토큰이 포함될 수 있으니 공유하지 않는다.

<details>
<summary>CLI 0.6.6에서 client.app.login.start 오류가 발생할 때</summary>

[번들 SDK의 메서드 이름 변경](https://github.com/beeper/cli/issues/61)으로 이메일 로그인 전에 실패할 수 있다. 해당 오류가 발생했을 때만 스택에 표시된 캐시 파일 경로를 확인한다. 아래 경로가 실제 경로와 다르면 수정한다.

```sh
login_js="$HOME/.cache/beeper-cli/binary/d0278be90c696398/dist/lib/setup-login.js"
if grep -qF 'client.app.login.' "$login_js" && [ ! -e "$login_js.bak" ]; then
  sed -i.bak 's/client\.app\.login\./client.app.setup./g' "$login_js"
fi
```

원본은 같은 위치의 `.bak` 파일에 남는다. 로그인 명령을 다시 실행한다. 이 수정은 사용자 캐시에만 적용되므로 캐시가 초기화되면 사라진다.

</details>

## 3. 게이트웨이 배포

운영 도메인의 DNS와 공인 HTTPS 연결을 준비한다. 공유기를 사용한다면 외부 80과 443을 Hooddy의 HTTP와 HTTPS 수신 포트로 각각 전달한다. 게이트웨이 자체는 기본적으로 `127.0.0.1:3003`에서 실행된다.

Hooddy flake에도 `inputs.bpr.url = "github:hooreique/bpr";`를 추가한다. 아래는 `hooddy.lib.hooddyConfiguration`의 모듈 목록 예시다. `outputs`에서 입력을 개별로 받는 구성이라면 `bpr`을 인자 목록에 넣고 `bpr.hooddyModules.default`로 참조한다.

```nix
modules = [
  inputs.bpr.hooddyModules.default
  {
    services.bpr = {
      enable = true;
      domain = "bpr.example.org";
    };
  }
];
```

실제 도메인은 비공개 설정에만 넣는다. 토큰, 방 ID, 메시지 원문은 Nix 설정과 Git에 넣지 않는다. Git으로 관리하는 Hooddy 구성에서 새 모듈 파일을 분리했다면 해당 파일이 Git에 인식되는지 확인한다.

```sh
cd ~/.config/hooddy
nix flake lock
hooddy switch
systemctl --user is-active hooddy hooddy-bpr
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3003/healthz
```

두 서비스가 `active`이고 로컬 상태 확인이 `204`이면 다음 단계로 넘어간다. 기존 배포에서 BPR 버전만 올릴 때는 `nix flake update bpr`로 잠금 파일의 변경을 확인한 뒤 전환한다. 별도의 Home Manager flake는 독립적으로 갱신한다.

## 4. ChatGPT와 Dot에서 연결 확인

ChatGPT의 플러그인 추가 화면에서 사용자 지정 MCP 서버를 선택한다. 아래 주소의 도메인을 교체한다. 각 경로를 별도 연결로 등록한다.

1. **BPR**에 `https://bpr.example.org/mcp`를 입력하고 인증 없음을 선택한다. Dot에서 `bpr_ping`을 호출해 UUID와 UTC 시각을 확인한다.
2. **BPR OAuth**에 `https://bpr.example.org/oauth/mcp`를 입력하고 OAuth 기본 설정을 사용한다. 브라우저에 `dot:probe`가 표시되면 서버에서 [승인 명령](README.md#승인과-폐기)을 실행한다. 명령의 연결 이름은 `probe`다.
3. Dot에서 `bpr_oauth_ping`을 호출한다. 15분 뒤 다시 호출해 재로그인 없이 성공하는지, `status probe`의 갱신 횟수가 늘었는지 확인한다.

공개 ping은 인증이나 실제 메시지 접근을 검증하지 않는다. 계정 연결은 필요한 권한만 선택해 진행한다.

## 5. 실제 계정 연결

### BPR Read로 방 하나 허용

서버에서 `beeper chats search -t server --read-only '검색어' --json`으로 대상 방을 확인한다. 출력에는 사적인 내용이 포함될 수 있다. 숫자형 로컬 ID 대신 해당 방의 `!`로 시작하는 Beeper 채팅 ID를 사용한다.

다음 명령은 ID를 셸 명령 이력에 남기지 않고 파일에 저장한다. 기존 방을 교체한다면 먼저 `revoke read`를 실행한다.

```sh
(
  umask 077
  dir="$HOME/.local/state/bpr"
  install -d -m 700 "$dir" || exit 1
  printf 'Beeper chat ID > '
  IFS= read -r room || exit 1
  case "$room" in
    '!'?*) printf '%s\n' "$room" > "$dir/room" && chmod 600 "$dir/room" ;;
    *) echo 'Expected a Beeper chat ID beginning with !' >&2; exit 1 ;;
  esac
)
```

Beeper에 접속할 자격증명을 선택한다. 이 단계는 ChatGPT에서 BPR에 연결할 때 사용하는 OAuth와 독립적이다.

- **읽기 전용 토큰**을 발급할 수 있다면 `~/.local/state/bpr/beeper.token`에 권한 0600으로 저장하고 `enableRead = true;`만 설정한다. [발급 도우미](scripts/connect-beeper.py)는 브라우저에서 Beeper 앱 승인이 가능한 환경을 전제로 한다.
- **Headless 서버**에서는 [앱 승인 시간 초과](https://github.com/beeper/cli/issues/84)가 발생할 수 있다. [Beeper 팀이 안내한 CLI 토큰](https://github.com/beeper/cli/issues/20#issuecomment-5836380089)을 쓰려면 아래 설정을 기존 `services.bpr`에 추가한다.

```nix
enableRead = true;
useCliToken = true;
```

CLI 방식은 `~/.beeper/targets/server.json`에서 토큰을 읽는다. 파일 권한은 0600이어야 한다. **CLI 토큰 자체에 쓰기 권한이 있을 수 있다.** Read의 방 제한과 쓰기 차단은 게이트웨이가 담당하므로 게이트웨이 프로세스가 침해되면 다른 방과 쓰기 기능도 노출될 수 있다.

`hooddy switch` 후 **BPR Read**를 `https://bpr.example.org/read/mcp`로 등록한다. OAuth 권한이 `beeper:read`인지 확인하고 `approve read`로 승인한다. Dot에서 `bpr_chats`를 호출한 다음 결과의 ID로 `bpr_messages`를 호출한다. 메시지 본문이 ChatGPT로 전달되어도 되는 방으로 검증한다.

### BPR Yolo로 전체 도구 허용

모든 계정에 대한 전송·수정·삭제를 허용할 때만 `services.bpr.enableYolo = true;`로 설정한다. Yolo는 `useCliToken`이나 Read의 방 설정과 관계없이 CLI의 읽기·쓰기 토큰을 사용한다. Read를 먼저 켤 필요는 없다.

`hooddy switch` 후 **BPR Yolo**를 `https://bpr.example.org/yolo/mcp`로 등록한다. OAuth 권한이 `beeper:full`인지 확인하고 `approve yolo`로 승인한다. 첫 검증은 도구 목록과 `get_accounts` 조회로 제한한다. 실제 메시지를 보낼 필요는 없다.

## 문제 해결

| 증상 | 확인할 항목 |
| --- | --- |
| 공개 주소의 `/healthz`가 404 | 로컬 전용 경로다. 서버에서 3003 포트로 확인한다. |
| OAuth 경로가 404 | 해당 기능의 활성화 옵션과 Hooddy가 고정한 BPR 버전을 확인한다. |
| 인증 없이 OAuth 경로를 호출하면 401 | 정상이다. 응답의 `WWW-Authenticate`가 권한과 메타데이터 주소를 안내한다. |
| 승인 명령에서 요청을 찾지 못함 | 연결 이름, 요청 번호, 5분 제한을 확인한다. 서비스 재시작 후에는 연결을 다시 시작한다. |
| Read에서 방이 보이지만 메시지 조회 실패 | 방 목록은 로컬 설정으로 생성된다. Beeper 상태, 타깃 주소, 토큰 파일 권한과 유효성을 따로 확인한다. |
| 브라우저에 Continue in the app 표시 | Beeper 자체의 OAuth 승인 단계다. Headless 환경에서는 위의 CLI 토큰 방식을 검토한다. |

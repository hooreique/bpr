# GUI 없이 Beeper로 카카오톡 대화 읽기

이 가이드는 기존 Beeper 계정에 **새 기기로 서버를 등록**하고, 이미 연결된 카카오톡 대화를 터미널에서 읽는 과정을 다룬다. NixOS x86_64에서 Beeper CLI 0.6.6과 Server 4.3.446으로 확인했다.

## 어떻게 동작하나

`beeper-server`가 백그라운드에서 Beeper 계정에 로그인하고 대화를 동기화한다. `beeper`는 이 서버의 로컬 API에 명령을 보내는 CLI다. 서버가 실행되는 컴퓨터에는 Beeper Desktop이나 그래픽 환경이 필요 없다.

처음에는 이메일 코드로 Beeper 계정에 로그인한다. 이어서 기존에 인증된 Beeper 앱에서 새 서버를 기기로 인증한다. 두 단계가 끝나고 초기 동기화까지 완료되면 CLI에서 대화를 조회할 수 있다.

이번 구성에서는 **Beeper Cloud 브리지**가 카카오톡과 통신한다. 같은 Beeper 계정에 이미 연결된 카카오톡을 그대로 사용하므로 서버에서 카카오톡에 다시 로그인할 필요가 없다.

## 준비물

- Nix의 `nix-command`와 `flakes` 기능을 사용할 수 있는 Linux 환경. 이 flake는 `x86_64-linux`와 `aarch64-linux`를 제공한다.
- 터미널과 인터넷 연결
- 기존 Beeper 계정과 로그인 코드를 받을 수 있는 이메일
- 같은 계정으로 로그인하고 기기 인증까지 마친 Beeper 앱. 새 기기 인증을 위해 휴대폰 등에서 열어 둔다.
- 카카오톡 대화를 조회하려면 해당 Beeper 계정에 연결된 카카오톡 Cloud 브리지. 연결 여부는 4단계에서 확인한다.

## 1. CLI와 서버 준비

CLI만 실행하려면 `nix run github:hooreique/bpr`을 사용한다. 이 가이드에서는 서버도 필요하므로 다음 명령으로 두 프로그램을 함께 사용할 수 있는 셸을 연다. 저장소를 복제할 필요는 없다.

```sh
nix shell github:hooreique/bpr github:hooreique/bpr#beeper-server
```

이미 저장소를 복제했다면 루트 디렉터리에서 `nix shell .# .#beeper-server`로도 같은 셸을 열 수 있다.

새 셸에서 CLI가 실행할 서버 경로를 지정한다.

```sh
export BEEPER_SERVER_BIN="$(command -v beeper-server)"
echo "$BEEPER_SERVER_BIN"
```

출력이 `/nix/store/…/bin/beeper-server`로 끝나면 준비가 됐다. 다음 단계에서 CLI가 서버를 직접 시작하므로 별도로 서버를 띄우거나 `--install`로 다시 내려받을 필요가 없다.

## 2. 서버 시작과 이메일 로그인

아래 주소를 **Beeper 계정 이메일**로 바꿔 실행한다.

```sh
beeper setup --server --email you@example.com
```

`Email code` 프롬프트가 나타나면 이메일로 받은 코드를 터미널에 입력한다. `Connected; setup paused`와 `initializing`이 표시되면 로그인은 성공했고 서버가 초기화 중이다. 3단계에서 상태를 확인한다.

### 이메일을 보내기 전에 `client.app.login.start` 오류가 난다면

CLI 0.6.6에서 로그인 코드가 번들 SDK에 없는 `client.app.login`을 호출하는 문제가 있었다. **이 오류가 발생한 경우에만** 아래 임시 수정을 적용한다. 오류 메시지의 `dist/lib/setup-login.js` 경로를 확인하고, 아래의 `d0278be90c696398` 부분이 다르면 실제 경로에 맞춘다.

```sh
login_js="$HOME/.cache/beeper-cli/binary/d0278be90c696398/dist/lib/setup-login.js"
if grep -qF 'client.app.login.' "$login_js" && [ ! -e "$login_js.bak" ]; then
  sed -i.bak 's/client\.app\.login\./client.app.setup./g' "$login_js"
fi
```

원본은 같은 디렉터리의 `setup-login.js.bak`에 남는다. 2단계의 로그인 명령을 다시 실행한다. 이 수정은 사용자 캐시에만 적용되며 캐시를 지우면 사라진다.

## 3. 새 기기 인증과 초기 동기화

`-t server`는 명령을 보낼 대상으로 방금 만든 서버를 지정한다. 먼저 현재 상태를 확인한다.

```sh
beeper status -t server
```

| 표시되는 상태 | 다음 단계 |
| --- | --- |
| `initializing` | 잠시 기다렸다가 상태를 다시 확인한다. |
| `needs-verification` | 아래 인증 명령을 실행한다. |
| `needs-first-sync` | 초기 동기화가 끝날 때까지 기다렸다가 상태를 다시 확인한다. |
| `ready` | 4단계로 진행한다. |

`needs-verification`일 때 실행한다.

```sh
beeper verify -t server
```

기존 Beeper 앱에서 새 기기 인증 요청을 열고 양쪽 안내를 따른다. 이모지나 숫자가 표시되면 두 기기에서 일치하는지 확인한 뒤 승인한다.

인증 후에는 상태를 다시 확인한다. 이때 `MAC already sent` 오류가 나오더라도 먼저 아래 결과를 확인한다. 이번에는 오류가 표시된 뒤 이미 `needs-first-sync`로 넘어갔고, 잠시 후 `ready`가 됐다.

```sh
beeper status -t server
```

## 4. 카카오톡 연결 확인

```sh
beeper bridges list -t server
```

`KakaoTalk`의 `cloud` 항목 아래에 계정과 `connected`가 표시되면 기존 연결을 사용할 수 있다. 같은 항목의 `limit reached`는 계정 추가 제한을 뜻한다. 이미 연결된 계정으로는 다음 단계에 진행할 수 있다.

연결된 계정이 없고 `cloud` 항목이 `available`이라면 목록에 표시되는 계정 추가 명령을 따른다. 브리지 ID가 `kakaotalk`이면 아래 명령으로 시작한다. 신규 연결 절차는 이번 환경에서 검증하지 않았다.

```sh
beeper accounts add kakaotalk -t server
```

## 5. 채팅방을 찾고 메시지 읽기

먼저 카카오톡 채팅방을 최대 5개 조회한다.

```sh
beeper chats list -t server --account kakaotalk --limit 5
```

원하는 방이 보이지 않으면 `검색어`를 방 제목이나 참여자 이름으로 바꿔 검색한다.

```sh
beeper chats search -t server --account kakaotalk '검색어'
```

결과에서 해당 방의 `id`를 찾는다. `@…:beeper.com`은 사용자 ID이고, `!…:beeper.com`은 채팅방 ID다. 아래 예시의 작은따옴표 안을 실제 채팅방 ID 전체로 바꾼다. zsh에서 `!`가 히스토리 확장으로 처리되지 않도록 작은따옴표는 유지한다.

```sh
beeper messages list -t server --chat '!example:beeper.com' --limit 20 --asc
```

최근 메시지 20개를 시간순으로 출력한다. 최신 메시지부터 보려면 `--asc`를 뺀다.

## 다음에 다시 사용할 때

새 터미널에서는 1단계를 다시 실행한다. 서버가 이미 실행 중이면 바로 `beeper status -t server`로 상태를 확인한다. 재부팅 등으로 서버가 꺼졌다면 저장된 프로필로 시작한다.

```sh
beeper targets start server
beeper status -t server
```

기본 설정에서는 `~/.beeper`에 프로필이 저장된다. 로그인 세션이 유효하면 이메일 로그인과 기기 인증을 반복할 필요가 없다. 이 flake는 부팅 시 서버를 자동으로 시작하는 서비스를 등록하지 않는다.

서버를 중지하려면 다음 명령을 실행한다.

```sh
beeper targets stop server
```

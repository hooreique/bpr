package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

var toolHints = map[string]string{
	"get_accounts":        "Beeper에 연결된 카카오톡(카톡, KakaoTalk) 등 메신저 계정과 계정 ID를 확인할 때 사용한다.",
	"search":              "사람 이름이나 단서 하나로 카톡 등 Beeper의 대화방, 단톡방 참여자, 메시지를 함께 찾을 때 사용한다.",
	"search_chats":        "카카오톡(카톡) 등 Beeper 대화방을 이름이나 참여자로 찾거나 안 읽은 방을 조회한다. 대화 내역을 읽을 때 쓸 chatID를 찾을 수 있다.",
	"get_chat":            "chatID를 아는 방의 정보, 참여자 일부와 마지막 활동을 확인한다. 대화 내용은 list_messages로 읽는다.",
	"list_messages":       "특정 카톡방 등 Beeper 대화방의 최근 메시지를 읽거나 대화 요약에 필요한 앞뒤 내용을 가져온다. chatID를 모르면 search_chats로 먼저 찾는다.",
	"search_messages":     "카카오톡(카톡) 등 Beeper 메시지에서 약속, 주소 같은 내용을 찾을 때 실제 대화에 나온 단어, 날짜, 발신자 등으로 검색한다. 특정 방의 최근 대화는 list_messages로 읽는다.",
	"search_contacts":     "카톡 등 연결된 메신저에서 연락처를 찾는다. 대화한 적 없는 사람도 검색할 수 있다.",
	"start_chat":          "상대와 일대일 대화방을 열거나 기존 방을 다시 사용한다. messageText를 넣으면 실제로 전송되므로 발송 요청이 있을 때만 넣는다.",
	"send_message":        "사용자가 카톡 등 Beeper 대화방에 메시지나 파일을 보내거나 특정 메시지에 답장을 전송해 달라고 할 때 사용한다. 문안 작성만 요청하면 호출하지 않는다.",
	"edit_message":        "이미 보낸 메시지의 본문을 수정해 달라는 요청에 사용한다. 수신자에게 수정 사실이 표시될 수 있다.",
	"delete_message":      "보낸 메시지를 삭제하거나 전송을 취소할 때 사용한다. 모두에게 삭제할지 확인한다.",
	"react":               "메시지에 이모지 공감을 달거나 내가 남긴 공감을 취소한다.",
	"archive_chat":        "대화방을 보관하거나 보관함에서 꺼낼 때 사용한다. 대화 내역은 유지된다.",
	"set_chat_reminder":   "특정 대화방을 나중에 다시 확인하도록 알림을 설정한다. 메시지를 예약 발송하는 기능은 없다.",
	"clear_chat_reminder": "특정 대화방에 설정한 리마인더를 취소한다.",
	"download_attachment": "카톡 등에서 받은 사진이나 첨부파일을 Beeper 서버에 내려받는다. 반환 경로는 서버 기준이다.",
	"upload_file":         "메시지에 첨부할 파일을 먼저 업로드한다. 상대에게 실제로 보내려면 send_message가 필요하다.",
	"focus_app":           "Beeper Desktop에서 대화나 메시지를 화면에 열거나 초안을 채운다. 데스크톱이 없는 서버에서는 지원되지 않을 수 있다.",
}

// Beeper returns a finite catalog as JSON or one JSON payload per SSE data
// line. Pass through oversized catalogs and unfamiliar frames unchanged.
func copyToolList(w io.Writer, r io.Reader, format string) {
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(body) > limit {
		io.Copy(w, io.MultiReader(bytes.NewReader(body), r))
		return
	}
	if format == "application/json" {
		w.Write(describeTools(body))
		return
	}
	for line := range bytes.SplitAfterSeq(body, []byte("\n")) {
		if bytes.HasPrefix(line, []byte("data:")) {
			payload := bytes.TrimSpace(line[len("data:"):])
			if len(payload) > 0 {
				line = bytes.Replace(line, payload, describeTools(payload), 1)
			}
		}
		w.Write(line)
	}
}

func describeTools(data []byte) []byte {
	var reply map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&reply) != nil || dec.Decode(new(any)) != io.EOF {
		return data
	}
	result, _ := reply["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	changed := false
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		name, _ := tool["name"].(string)
		desc, ok := tool["description"].(string)
		if hint := toolHints[name]; hint != "" && ok && !strings.HasPrefix(desc, hint) {
			tool["description"] = hint + "\n" + desc
			changed = true
		}
	}
	if !changed {
		return data
	}
	out, err := json.Marshal(reply)
	if err != nil {
		return data
	}
	return out
}

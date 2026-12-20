package main

import (
	"strings"
	"testing"
)

func TestToolDescriptions(t *testing.T) {
	const before = `{"id":9007199254740993,"result":{"tools":[{"description":"original","inputSchema":{"type":"object"},"name":"search_chats"},{"description":"other","name":"future"}]}}`
	after := strings.Replace(before, "original", toolHints["search_chats"]+`\noriginal`, 1)
	if !strings.Contains(after, "카톡") {
		t.Fatal("missing KakaoTalk hint")
	}
	for _, tt := range []struct{ format, body, want string }{
		{"application/json", before, after},
		{"application/json", after, after},
		{"application/json", before + "!", before + "!"},
		{"text/event-stream", ": heartbeat\r\nevent: message\r\ndata: " + before + "\r\n\r\ndata:{}\n\n", ": heartbeat\r\nevent: message\r\ndata: " + after + "\r\n\r\ndata:{}\n\n"},
	} {
		var dest strings.Builder
		copyToolList(&dest, strings.NewReader(tt.body), tt.format)
		if dest.String() != tt.want {
			t.Errorf("%s: got %q, want %q", tt.format, dest.String(), tt.want)
		}
	}
}

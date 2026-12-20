package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestProbe(t *testing.T) {
	srv := httptest.NewServer(handler(nil))
	defer srv.Close()
	ctx := t.Context()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 1 || list.Tools[0].Name != "bpr_ping" || !list.Tools[0].Annotations.ReadOnlyHint {
		t.Fatal("expected only read-only bpr_ping")
	}
	var last string
	for range 2 {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "bpr_ping", Arguments: struct{}{}})
		if err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		var p reply
		if err := json.Unmarshal(payload, &p); err != nil {
			t.Fatal(err)
		}
		if uuid.Validate(p.ID) != nil || p.ID == last {
			t.Fatal("expected fresh UUID")
		}
		if _, err := time.Parse(time.RFC3339Nano, p.Time); err != nil {
			t.Fatal(err)
		}
		last = p.ID
	}
}

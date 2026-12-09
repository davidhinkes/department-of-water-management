package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/davidhinkes/department-of-water-management/server/game"
)

// TestMain makes sure no test can reach the real Claude API: the key is removed from the
// environment before anything runs, and claudeAI.Call refuses to run under `go test`.
func TestMain(m *testing.M) {
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Exit(m.Run())
}

func TestTestsNeverCallRealClaude(t *testing.T) {
	// Even with a key present, a server built in a test can't spend tokens.
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-not-a-real-key")
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1") // and nowhere to send them anyway
	s, err := newServer(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ai.Call(context.Background(), game.Request{Role: "npc"})
	if err == nil || !strings.Contains(err.Error(), "during tests") {
		t.Fatalf("the tripwire must refuse real calls in tests, got %v", err)
	}
}

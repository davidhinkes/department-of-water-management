package game

import (
	"os"
	"testing"
)

// The engine tests use MockAI and fakeAI only. Removing the key is belt and braces.
func TestMain(m *testing.M) {
	os.Unsetenv("ANTHROPIC_API_KEY")
	os.Exit(m.Run())
}

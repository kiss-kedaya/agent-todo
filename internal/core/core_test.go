package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTodoStatus(t *testing.T) {
	cases := []struct {
		raw     string
		want    TodoStatus
		wantErr bool
	}{
		{raw: "open", want: StatusOpen},
		{raw: "waiting", want: StatusWaiting},
		{raw: " WAITING ", want: StatusWaiting},
		{raw: " IN_PROGRESS ", want: StatusInProgress},
		{raw: "done", want: StatusDone},
		{raw: "unknown", wantErr: true},
		{raw: "", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := ParseStatus(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveProjectKeyGitRootAndNormalization(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	sub := filepath.Join(root, "cmd", "subpkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}

	keyRoot, nameRoot, err := ResolveProjectKey(root)
	if err != nil {
		t.Fatalf("ResolveProjectKey(root): %v", err)
	}
	keySub, nameSub, err := ResolveProjectKey(sub)
	if err != nil {
		t.Fatalf("ResolveProjectKey(sub): %v", err)
	}
	if keyRoot != keySub {
		t.Fatalf("subdir project_key %q != git root project_key %q", keySub, keyRoot)
	}
	if nameRoot != nameSub {
		t.Fatalf("subdir project_name %q != git root project_name %q", nameSub, nameRoot)
	}

	// Mixed slashes must produce the exact same key.
	mixed := filepath.ToSlash(sub) + "/"
	keyMixed, _, err := ResolveProjectKey(mixed)
	if err != nil {
		t.Fatalf("ResolveProjectKey(mixed): %v", err)
	}
	if keyMixed != keyRoot {
		t.Fatalf("mixed slash key %q != %q", keyMixed, keyRoot)
	}

	if runtime.GOOS == "windows" && len(root) >= 2 && root[1] == ':' {
		lower := string(root[0]|0x20) + root[1:]
		keyLower, _, err := ResolveProjectKey(lower)
		if err != nil {
			t.Fatalf("ResolveProjectKey(lower): %v", err)
		}
		if keyLower != keyRoot {
			t.Fatalf("lowercase drive key %q != %q", keyLower, keyRoot)
		}
	}
}

func TestResolveProjectKeyNonGitFallback(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "leaf")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	key, name, err := ResolveProjectKey(sub)
	if err != nil {
		t.Fatalf("ResolveProjectKey: %v", err)
	}
	if name != "leaf" {
		t.Fatalf("got name %q, want leaf", name)
	}
	if key == "" {
		t.Fatal("expected non-empty project key")
	}
}

func TestResolveAgentIDPrecedence(t *testing.T) {
	t.Setenv("TODO_AGENT_ID", "env-agent")

	cases := []struct {
		name string
		in   AgentIdentityInput
		want string
	}{
		{
			name: "explicit overrides env and session",
			in: AgentIdentityInput{
				Explicit:        "custom-agent",
				Client:          "codex",
				SessionOrConvID: "sess-1",
				ClientInfoName:  "mcp-client",
				PID:             42,
			},
			want: "custom-agent",
		},
		{
			name: "env overrides session and clientInfo",
			in: AgentIdentityInput{
				Client:          "codex",
				SessionOrConvID: "sess-1",
				ClientInfoName:  "mcp-client",
				PID:             42,
			},
			want: "env-agent",
		},
		{
			name: "client and session overrides clientInfo",
			in: AgentIdentityInput{
				EnvAgentID:      " ",
				Client:          "claude-code",
				SessionOrConvID: "abc-123",
				ClientInfoName:  "mcp-client",
				PID:             42,
			},
			want: "claude-code:abc-123",
		},
		{
			name: "clientInfo fallback",
			in: AgentIdentityInput{
				ClientInfoName:    "cursor-mcp",
				ClientInfoVersion: "1.2",
				PID:               99,
			},
			want: "cursor-mcp@1.2-99",
		},
		{
			name: "host-pid fallback",
			in: AgentIdentityInput{
				Hostname: "devbox",
				PID:      777,
			},
			want: "devbox-777",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name != "explicit overrides env and session" && tc.name != "env overrides session and clientInfo" {
				t.Setenv("TODO_AGENT_ID", "")
			}
			got := ResolveAgentID(tc.in)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

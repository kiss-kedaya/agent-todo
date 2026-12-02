package core

import (
	"fmt"
	"os"
	"strings"
)

// AgentIdentityInput holds signals used to derive a deterministic agent ID.
// Precedence: Explicit > TODO_AGENT_ID > client:session_or_conv_id > clientInfo > host-pid fallback.
type AgentIdentityInput struct {
	Explicit          string
	EnvAgentID        string
	Client            string
	SessionOrConvID   string
	SubagentType      string
	ClientInfoName    string
	ClientInfoVersion string
	PID               int
	Hostname          string
}

// ResolveAgentID computes the canonical agent identifier using the fixed
// precedence order:
// explicit > TODO_AGENT_ID > client:session_or_conv_id > clientInfo > host-pid fallback.
func ResolveAgentID(in AgentIdentityInput) string {
	if v := sanitizeAgentPart(in.Explicit); v != "" {
		return v
	}

	envID := in.EnvAgentID
	if envID == "" {
		envID = os.Getenv("TODO_AGENT_ID")
	}
	if v := sanitizeAgentPart(envID); v != "" {
		return v
	}

	client := sanitizeAgentPart(in.Client)
	sess := sanitizeAgentPart(in.SessionOrConvID)
	sub := sanitizeAgentPart(in.SubagentType)

	if client != "" && sess != "" {
		if sub != "" {
			return fmt.Sprintf("%s:%s:%s", client, sess, sub)
		}
		return fmt.Sprintf("%s:%s", client, sess)
	}
	if sess != "" {
		if sub != "" {
			return fmt.Sprintf("session:%s:%s", sess, sub)
		}
		return fmt.Sprintf("session:%s", sess)
	}

	pid := in.PID
	if pid <= 0 {
		pid = os.Getpid()
	}

	if info := sanitizeAgentPart(in.ClientInfoName); info != "" {
		if ver := sanitizeAgentPart(in.ClientInfoVersion); ver != "" {
			return fmt.Sprintf("%s@%s-%d", info, ver, pid)
		}
		return fmt.Sprintf("%s-%d", info, pid)
	}

	if client != "" {
		return fmt.Sprintf("%s-%d", client, pid)
	}

	host := sanitizeAgentPart(in.Hostname)
	if host == "" {
		if h, err := os.Hostname(); err == nil {
			host = sanitizeAgentPart(h)
		}
	}
	if host == "" {
		host = "local"
	}
	return fmt.Sprintf("%s-%d", host, pid)
}

func sanitizeAgentPart(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strings.Join(strings.Fields(s), "_")
}

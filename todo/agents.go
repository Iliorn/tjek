package todo

import "strings"

// agentKinds are the coding agents that say which chat a command comes from,
// so that the name they sign with carries it (AgentAuthor).
var agentKinds = []string{"claude", "codex"}

// AgentAuthor reports whether an author's name is one tjek gives a coding
// agent: its kind and four hex digits standing for its chat, claude-2b91. An
// agent that names no chat signs with its bare kind, which is also a name a
// person can have, so it counts as a person.
func AgentAuthor(name string) bool {
	for _, kind := range agentKinds {
		if chat, ok := strings.CutPrefix(name, kind+"-"); ok {
			return isChatHash(chat)
		}
	}
	return false
}

func isChatHash(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ClosedByAgent reports whether a coding agent closed the task, read from the
// newest close in its history. A task closed before history was kept has none
// and counts as closed by a person.
func (t *Todo) ClosedByAgent() bool {
	for i := len(t.History) - 1; i >= 0; i-- {
		if t.History[i].Action == ActionClosed {
			return AgentAuthor(t.History[i].Author)
		}
	}
	return false
}

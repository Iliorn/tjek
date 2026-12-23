package todo

import "testing"

func TestAgentAuthor(t *testing.T) {
	for name, want := range map[string]bool{
		"claude-2b91":     true,
		"codex-7f3a":      true,
		"claude":          false, // a person's name too
		"Claude Monet":    false,
		"claude-2b9":      false,
		"claude-2b911":    false,
		"claude-mark":     false,
		"mark-2024":       false,
		"nightly-import":  false,
		"mark":            false,
		"":                false,
		"my-claude-2b91":  false,
		"claude-2B91":     false,
		"claude-2b91-cli": false,
	} {
		if got := AgentAuthor(name); got != want {
			t.Errorf("AgentAuthor(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestClosedByAgent(t *testing.T) {
	ev := func(action, author string) Event { return Event{Action: action, Author: author} }
	for name, c := range map[string]struct {
		history []Event
		want    bool
	}{
		"no history":                          {nil, false},
		"closed by an agent":                  {[]Event{ev(ActionCreated, "mark"), ev(ActionClosed, "claude-2b91")}, true},
		"closed by a person":                  {[]Event{ev(ActionCreated, "claude-2b91"), ev(ActionClosed, "mark")}, false},
		"the newest close counts":             {[]Event{ev(ActionClosed, "claude-2b91"), ev(ActionReopened, "mark"), ev(ActionClosed, "mark")}, false},
		"an edit after the close is no close": {[]Event{ev(ActionClosed, "claude-2b91"), ev(ActionEdited, "mark")}, true},
	} {
		if got := (&Todo{History: c.history}).ClosedByAgent(); got != c.want {
			t.Errorf("%s: ClosedByAgent = %v, want %v", name, got, c.want)
		}
	}
}

package main

import (
	"strings"
	"testing"
)

func TestKeywordsAreBPETokenized(t *testing.T) {
	if got := strings.Count(wakeKeywords, "\n"); got != 4 {
		t.Errorf("wake keyword lines = %d, want 4", got)
	}
	if !strings.Contains(wakeKeywords, "▁HE Y") {
		t.Error("wake keywords missing ▁HE Y")
	}
	if !strings.HasSuffix(wakeKeywords, "\n") {
		t.Error("wake keywords should end with a newline")
	}

	checks := []string{
		"▁O P EN",
		"▁O P EN ▁MIN I #0.05",
		"▁MIN I #0.05",
		"▁O P EN ▁CHA T G P T #0.05",
		"▁O P EN ▁CHA T ▁G P T #0.05",
		"▁O P EN ▁CHA T ▁G P #0.05",
		"▁CHA T G P T #0.08",
		"▁CHA T ▁G P #0.08",
		"▁O P EN ▁C LA U DE #0.05",
		"▁C LA #0.05",
		"▁CON T IN U E",
		"▁RE S U ME #0.15",
		"▁ST O P",
		"▁HELP #0.08",
		"▁NEVER ▁MIN D",
	}
	for _, check := range checks {
		if !strings.Contains(commandKeywords, check) {
			t.Errorf("command keywords missing %q", check)
		}
	}
	if !strings.HasSuffix(commandKeywords, "\n") {
		t.Error("command keywords should end with a newline")
	}

	if miniKeywords != "▁MIN I #0.05\n" {
		t.Errorf("mini keywords = %q", miniKeywords)
	}

	for _, check := range []string{"▁MIN #0.05", "▁CHA #0.05", "▁CHA T #0.05", "▁C LA #0.05", "▁C L O #0.05"} {
		if !strings.Contains(pendingKeywords, check) {
			t.Errorf("pending keywords missing %q", check)
		}
	}
}

func TestPendingCommandForKeyword(t *testing.T) {
	cases := map[string]VoiceCommand{
		"MIN":  VoiceMini,
		"CHA":  VoiceChatGpt,
		"CHAT": VoiceChatGpt,
		"C LA": VoiceClaude,
		"C LO": VoiceClaude,
	}
	for keyword, want := range cases {
		got, ok := pendingCommandForKeyword(keyword)
		if !ok || got != want {
			t.Errorf("pendingCommandForKeyword(%q) = %v, %v; want %v", keyword, got, ok, want)
		}
	}
	if _, ok := pendingCommandForKeyword("HEY OPENCODE"); ok {
		t.Error("HEY OPENCODE should not be a pending command")
	}
}

func TestClassifiesAllCommands(t *testing.T) {
	cases := map[string]VoiceCommand{
		"OPEN":         VoiceOpen,
		"OPEN MINI":    VoiceMini,
		"MINI":         VoiceMini,
		"OPEN CHATGPT": VoiceChatGpt,
		"CHATGPT":      VoiceChatGpt,
		"CHAT GP":      VoiceChatGpt,
		"OPEN CLAUDE":  VoiceClaude,
		"CLAUDE":       VoiceClaude,
		"CONTINUE":     VoiceContinue,
		"RESUME":       VoiceContinue,
		"resume":       VoiceContinue,
		"STOP":         VoiceStop,
		"HELP":         VoiceHelp,
		"NEVER MIND":   VoiceNeverMind,
		"nevermind":    VoiceNeverMind,
	}
	for keyword, want := range cases {
		got, ok := classifyCommand(keyword)
		if !ok || got != want {
			t.Errorf("classifyCommand(%q) = %v, %v; want %v", keyword, got, ok, want)
		}
	}
	if _, ok := classifyCommand("something else"); ok {
		t.Error("unknown keyword should not classify")
	}
}

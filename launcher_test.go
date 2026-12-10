package main

import (
	"slices"
	"testing"
)

func continueRun() runCommand {
	return runCommand{program: "opencode", args: []string{"--continue"}}
}

func TestBuildsOpencodeMiniCommand(t *testing.T) {
	if got := runCommandFor(LaunchMini).shellLine(); got != "opencode mini" {
		t.Errorf("mini command = %q", got)
	}
}

func TestBuildsBrowserCommands(t *testing.T) {
	if got := runCommandFor(LaunchChatGpt).shellLine(); got != "firefox --new-tab https://chatgpt.com" {
		t.Errorf("chatgpt command = %q", got)
	}
	if got := runCommandFor(LaunchClaude).shellLine(); got != "firefox --new-tab https://claude.ai" {
		t.Errorf("claude command = %q", got)
	}

	if url, ok := browserURL(LaunchChatGpt); !ok || url != "https://chatgpt.com" {
		t.Errorf("chatgpt url = %q, %v", url, ok)
	}
	if url, ok := browserURL(LaunchClaude); !ok || url != "https://claude.ai" {
		t.Errorf("claude url = %q, %v", url, ok)
	}
	if _, ok := browserURL(LaunchNew); ok {
		t.Error("LaunchNew should not open a browser")
	}
}

func TestMapsEnvironmentAliases(t *testing.T) {
	cases := map[string]string{
		"xterm-kitty":        "kitty",
		"WezTerm":            "wezterm",
		"org.gnome.Terminal": "gnome-terminal",
	}
	for alias, want := range cases {
		definition := definitionForAlias(alias)
		if definition == nil || definition.command != want {
			t.Errorf("definitionForAlias(%q) = %v, want %q", alias, definition, want)
		}
	}
	if definitionForAlias("vscode") != nil {
		t.Error("vscode should not resolve to a terminal")
	}
}

func TestBuildsKittyArguments(t *testing.T) {
	want := []string{
		"--detach", "--title", "OpenCode", "--directory", "/home/tester",
		"opencode", "--continue",
	}
	if got := terminalArgs(termKitty, "OpenCode", "/home/tester", continueRun()); !slices.Equal(got, want) {
		t.Errorf("kitty args = %#v, want %#v", got, want)
	}
}

func TestBuildsGhosttyArguments(t *testing.T) {
	want := []string{
		"--title=OpenCode", "--working-directory=/home/tester", "-e",
		"opencode", "--continue",
	}
	if got := terminalArgs(termGhostty, "OpenCode", "/home/tester", continueRun()); !slices.Equal(got, want) {
		t.Errorf("ghostty args = %#v, want %#v", got, want)
	}
}

func TestBuildsAlacrittyArguments(t *testing.T) {
	want := []string{
		"--working-directory", "/home/tester", "--title", "OpenCode", "-e",
		"opencode", "--continue",
	}
	if got := terminalArgs(termAlacritty, "OpenCode", "/home/tester", continueRun()); !slices.Equal(got, want) {
		t.Errorf("alacritty args = %#v, want %#v", got, want)
	}
}

func TestBuildsKonsoleArguments(t *testing.T) {
	want := []string{
		"--separate", "--workdir", "/home/tester", "--title", "OpenCode", "-e",
		"opencode", "--continue",
	}
	if got := terminalArgs(termKonsole, "OpenCode", "/home/tester", continueRun()); !slices.Equal(got, want) {
		t.Errorf("konsole args = %#v, want %#v", got, want)
	}
}

func TestBuildsGnomeTerminalArguments(t *testing.T) {
	want := []string{
		"--window", "--title=OpenCode", "--working-directory=/home/tester", "--",
		"opencode", "--continue",
	}
	if got := terminalArgs(termGnome, "OpenCode", "/home/tester", continueRun()); !slices.Equal(got, want) {
		t.Errorf("gnome args = %#v, want %#v", got, want)
	}
}

func TestBuildsWezTermArguments(t *testing.T) {
	want := []string{
		"start", "--cwd", "/home/tester", "--", "opencode", "--continue",
	}
	if got := terminalArgs(termWezTerm, "OpenCode", "/home/tester", continueRun()); !slices.Equal(got, want) {
		t.Errorf("wezterm args = %#v, want %#v", got, want)
	}
}

func TestQuotesCommandsForTilix(t *testing.T) {
	run := runCommand{program: "opencode", args: []string{"--title", "two words"}}
	if got := run.shellLine(); got != "opencode --title 'two words'" {
		t.Errorf("shell line = %q", got)
	}
	if got := shellQuote("it's"); got != `'it'\''s'` {
		t.Errorf("shellQuote = %q", got)
	}
}

package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed scripts/opencode-voice-help.sh
var embeddedHelpScript string

type LaunchMode int

const (
	LaunchNew LaunchMode = iota
	LaunchMini
	LaunchChatGpt
	LaunchClaude
	LaunchContinue
	LaunchHelp
)

type terminalKind int

const (
	termKitty terminalKind = iota
	termGhostty
	termAlacritty
	termKonsole
	termGnome
	termWezTerm
	termPtyxis
	termFoot
	termXfce
	termTilix
	termTerminator
	termXterm
	termGenericDashE
	termXdgExec
)

type terminalDefinition struct {
	command string
	aliases []string
	kind    terminalKind
}

// terminalDefinitions lists known terminals in auto-detection order. The first
// installed one wins after the user's environment and desktop preferences have
// been considered.
var terminalDefinitions = []terminalDefinition{
	{command: "kitty", aliases: []string{"kitty", "xterm-kitty"}, kind: termKitty},
	{command: "ghostty", aliases: []string{"ghostty", "xterm-ghostty", "com.mitchellh.ghostty"}, kind: termGhostty},
	{command: "alacritty", aliases: []string{"alacritty"}, kind: termAlacritty},
	{command: "konsole", aliases: []string{"konsole"}, kind: termKonsole},
	{command: "gnome-terminal", aliases: []string{"gnome-terminal", "gnome-terminal-server", "org.gnome.terminal"}, kind: termGnome},
	{command: "wezterm", aliases: []string{"wezterm", "wezterm-gui"}, kind: termWezTerm},
	{command: "ptyxis", aliases: []string{"ptyxis"}, kind: termPtyxis},
	{command: "foot", aliases: []string{"foot", "footclient"}, kind: termFoot},
	{command: "xfce4-terminal", aliases: []string{"xfce4-terminal"}, kind: termXfce},
	{command: "tilix", aliases: []string{"tilix"}, kind: termTilix},
	{command: "terminator", aliases: []string{"terminator"}, kind: termTerminator},
	{command: "xterm", aliases: []string{"xterm"}, kind: termXterm},
	{command: "x-terminal-emulator", aliases: []string{"x-terminal-emulator"}, kind: termGenericDashE},
	{command: "xdg-terminal-exec", aliases: []string{"xdg-terminal-exec"}, kind: termXdgExec},
}

var fallbackOrder = []string{
	"kitty",
	"ghostty",
	"alacritty",
	"konsole",
	"gnome-terminal",
	"wezterm",
	"ptyxis",
	"foot",
	"xfce4-terminal",
	"tilix",
	"terminator",
	"xterm",
	"x-terminal-emulator",
}

type terminal struct {
	program    string
	definition *terminalDefinition
}

func (t terminal) name() string {
	return t.definition.command
}

type runCommand struct {
	program string
	args    []string
}

func (r runCommand) shellLine() string {
	parts := make([]string, 0, len(r.args)+1)
	parts = append(parts, shellQuote(r.program))
	for _, arg := range r.args {
		parts = append(parts, shellQuote(arg))
	}
	return strings.Join(parts, " ")
}

func Launch(mode LaunchMode, terminalOverride *string) (string, error) {
	if url, ok := browserURL(mode); ok {
		return launchFirefox(url)
	}

	term, err := detectTerminal(terminalOverride)
	if err != nil {
		return "", err
	}

	run := runCommandFor(mode)
	args := terminalArgs(term.definition.kind, title(mode), homeDir(), run)
	command := exec.Command(term.program, args...)
	command.Dir = homeDir()

	if err := command.Start(); err != nil {
		return "", fmt.Errorf("could not start %s: %w", term.name(), err)
	}

	// Reap the child eventually without blocking the detector loop.
	go func() { _ = command.Wait() }()

	return term.name(), nil
}

func browserURL(mode LaunchMode) (string, bool) {
	switch mode {
	case LaunchChatGpt:
		return "https://chatgpt.com", true
	case LaunchClaude:
		return "https://claude.ai", true
	default:
		return "", false
	}
}

func launchFirefox(url string) (string, error) {
	firefox, ok := findInPath("firefox")
	if !ok {
		return "", fmt.Errorf("Firefox was not found in PATH. Install Firefox or add it to PATH")
	}

	// --new-tab reuses a running Firefox instance and starts Firefox when it is
	// not running yet. That gives one deterministic command for both cases.
	command := exec.Command(firefox, "--new-tab", url)
	command.Dir = homeDir()

	if err := command.Start(); err != nil {
		return "", fmt.Errorf("could not start Firefox: %w", err)
	}

	go func() { _ = command.Wait() }()

	return "Firefox", nil
}

func detectTerminal(terminalOverride *string) (terminal, error) {
	if terminalOverride != nil {
		return resolveExplicit(*terminalOverride)
	}

	if value := os.Getenv("OPENCODE_VOICE_TERMINAL"); value != "" {
		value = strings.TrimSpace(value)
		if value != "" && !strings.EqualFold(value, "auto") {
			return resolveExplicit(value)
		}
	}

	if term, ok := terminalFromEnv("TERMINAL"); ok {
		return term, nil
	}
	if term, ok := terminalFromHints(); ok {
		return term, nil
	}
	if term, ok := terminalFromEnvironmentProgram(); ok {
		return term, nil
	}
	if term, ok := terminalFromTerm(); ok {
		return term, nil
	}
	if term, ok := xdgTerminalExec(); ok {
		return term, nil
	}

	for _, name := range desktopPreferences() {
		if term, ok := findTerminal(name); ok {
			return term, nil
		}
	}
	for _, name := range fallbackOrder {
		if term, ok := findTerminal(name); ok {
			return term, nil
		}
	}

	return terminal{}, fmt.Errorf(
		"no supported terminal emulator found. Install one of: %s. Or set --terminal <NAME> / OPENCODE_VOICE_TERMINAL",
		strings.Join(supportedNames(), ", "))
}

func resolveExplicit(value string) (terminal, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return terminal{}, fmt.Errorf("terminal name is empty")
	}

	definition := definitionForAlias(value)
	if definition == nil {
		return terminal{}, fmt.Errorf(
			"unsupported terminal emulator '%s'. Supported: %s",
			value, strings.Join(supportedNames(), ", "))
	}

	program, ok := resolveProgram(value, definition)
	if !ok {
		return terminal{}, fmt.Errorf(
			"terminal emulator '%s' was not found in PATH or as an executable path", value)
	}

	return terminal{program: program, definition: definition}, nil
}

func resolveProgram(value string, definition *terminalDefinition) (string, bool) {
	if strings.Contains(value, "/") {
		if isExecutable(value) {
			return value, true
		}
		return "", false
	}
	return findInPath(definition.command)
}

func terminalFromEnv(variable string) (terminal, bool) {
	value := os.Getenv(variable)
	if value == "" {
		return terminal{}, false
	}

	fields := strings.Fields(value)
	if len(fields) == 0 {
		return terminal{}, false
	}

	definition := definitionForAlias(fields[0])
	if definition == nil {
		return terminal{}, false
	}

	program, ok := resolveProgram(fields[0], definition)
	if !ok {
		return terminal{}, false
	}

	return terminal{program: program, definition: definition}, true
}

func terminalFromHints() (terminal, bool) {
	if envAny("KITTY_PID", "KITTY_WINDOW_ID") {
		return findTerminal("kitty")
	}
	if envAny("GHOSTTY_RESOURCES_DIR") {
		return findTerminal("ghostty")
	}
	if envAny("ALACRITTY_SOCKET", "ALACRITTY_WINDOW_ID") {
		return findTerminal("alacritty")
	}
	if envAny("WEZTERM_PANE") {
		return findTerminal("wezterm")
	}
	if envAny("KONSOLE_VERSION") {
		return findTerminal("konsole")
	}

	return terminal{}, false
}

func envAny(variables ...string) bool {
	for _, variable := range variables {
		if os.Getenv(variable) != "" {
			return true
		}
	}
	return false
}

func terminalFromEnvironmentProgram() (terminal, bool) {
	value := os.Getenv("TERM_PROGRAM")
	if value == "" {
		return terminal{}, false
	}

	definition := definitionForAlias(value)
	if definition == nil {
		return terminal{}, false
	}

	program, ok := resolveProgram(value, definition)
	if !ok {
		return terminal{}, false
	}

	return terminal{program: program, definition: definition}, true
}

func terminalFromTerm() (terminal, bool) {
	term := strings.ToLower(os.Getenv("TERM"))
	if term == "" {
		return terminal{}, false
	}

	var alias string
	switch {
	case strings.Contains(term, "kitty"):
		alias = "kitty"
	case strings.Contains(term, "ghostty"):
		alias = "ghostty"
	case strings.HasPrefix(term, "foot"):
		alias = "foot"
	case strings.Contains(term, "alacritty"):
		alias = "alacritty"
	case strings.Contains(term, "wezterm"):
		alias = "wezterm"
	case strings.Contains(term, "konsole"):
		alias = "konsole"
	case strings.Contains(term, "xfce"):
		alias = "xfce4-terminal"
	case strings.Contains(term, "tilix"):
		alias = "tilix"
	case strings.Contains(term, "terminator"):
		alias = "terminator"
	case strings.Contains(term, "ptyxis"):
		alias = "ptyxis"
	default:
		return terminal{}, false
	}

	return findTerminal(alias)
}

func xdgTerminalExec() (terminal, bool) {
	definition := definitionByName("xdg-terminal-exec")
	if definition == nil {
		return terminal{}, false
	}

	program, ok := findInPath("xdg-terminal-exec")
	if !ok {
		return terminal{}, false
	}

	output, err := exec.Command(program, "--print-cmd", "--", "true").Output()
	if err != nil || len(output) == 0 {
		return terminal{}, false
	}

	return terminal{program: program, definition: definition}, true
}

func desktopPreferences() []string {
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))

	switch {
	case strings.Contains(desktop, "kde"):
		return []string{"konsole"}
	case strings.Contains(desktop, "gnome") ||
		strings.Contains(desktop, "unity") ||
		strings.Contains(desktop, "budgie") ||
		strings.Contains(desktop, "cinnamon"):
		return []string{"gnome-terminal", "ptyxis"}
	case strings.Contains(desktop, "xfce"):
		return []string{"xfce4-terminal"}
	default:
		return nil
	}
}

func findTerminal(name string) (terminal, bool) {
	definition := definitionByName(name)
	if definition == nil {
		return terminal{}, false
	}

	program, ok := findInPath(name)
	if !ok {
		return terminal{}, false
	}

	return terminal{program: program, definition: definition}, true
}

func definitionByName(name string) *terminalDefinition {
	for i := range terminalDefinitions {
		if terminalDefinitions[i].command == name {
			return &terminalDefinitions[i]
		}
	}
	return nil
}

func definitionForAlias(value string) *terminalDefinition {
	name := value
	if index := strings.LastIndex(value, "/"); index >= 0 {
		name = value[index+1:]
	}
	name = strings.TrimSpace(name)

	for i := range terminalDefinitions {
		for _, alias := range terminalDefinitions[i].aliases {
			if strings.EqualFold(alias, name) {
				return &terminalDefinitions[i]
			}
		}
	}

	return nil
}

func findInPath(name string) (string, bool) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	return path, true
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func supportedNames() []string {
	names := make([]string, 0, len(terminalDefinitions))
	for _, definition := range terminalDefinitions {
		names = append(names, definition.command)
	}
	return names
}

func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

func runCommandFor(mode LaunchMode) runCommand {
	switch mode {
	case LaunchMini:
		return runCommand{program: "opencode", args: []string{"mini"}}
	case LaunchChatGpt:
		return runCommand{program: "firefox", args: []string{"--new-tab", "https://chatgpt.com"}}
	case LaunchClaude:
		return runCommand{program: "firefox", args: []string{"--new-tab", "https://claude.ai"}}
	case LaunchContinue:
		return runCommand{program: "opencode", args: []string{"--continue"}}
	case LaunchHelp:
		if script, ok := helpScriptPath(); ok {
			return runCommand{program: script}
		}
		return runCommand{program: "bash", args: []string{"-c", embeddedHelpScript}}
	default:
		return runCommand{program: "opencode"}
	}
}

func title(mode LaunchMode) string {
	switch mode {
	case LaunchHelp:
		return "OpenCode Voice Help"
	case LaunchMini:
		return "OpenCode Mini"
	case LaunchChatGpt:
		return "ChatGPT"
	case LaunchClaude:
		return "Claude"
	default:
		return "OpenCode"
	}
}

func terminalArgs(kind terminalKind, title string, workdir string, run runCommand) []string {
	switch kind {
	case termKitty:
		return withRun([]string{"--detach", "--title", title, "--directory", workdir}, run)
	case termGhostty:
		return withRun([]string{"--title=" + title, "--working-directory=" + workdir, "-e"}, run)
	case termAlacritty:
		return withRun([]string{"--working-directory", workdir, "--title", title, "-e"}, run)
	case termKonsole:
		return withRun([]string{"--separate", "--workdir", workdir, "--title", title, "-e"}, run)
	case termGnome:
		return withRun([]string{"--window", "--title=" + title, "--working-directory=" + workdir, "--"}, run)
	case termWezTerm:
		return withRun([]string{"start", "--cwd", workdir, "--"}, run)
	case termPtyxis:
		return withRun([]string{"--new-window", "--title=" + title, "--working-directory", workdir, "--"}, run)
	case termFoot:
		return withRun([]string{"--title=" + title, "--working-directory=" + workdir}, run)
	case termXfce:
		return withRun([]string{"--title=" + title, "--working-directory=" + workdir, "-x"}, run)
	case termTilix:
		return []string{"--title=" + title, "--working-directory=" + workdir, "-e", run.shellLine()}
	case termTerminator:
		return withRun([]string{"--title=" + title, "--working-directory=" + workdir, "-x"}, run)
	case termXterm:
		return withRun([]string{"-T", title, "-e"}, run)
	case termGenericDashE:
		return withRun([]string{"-e"}, run)
	case termXdgExec:
		return withRun([]string{"--title=" + title, "--dir=" + workdir, "--"}, run)
	default:
		return withRun(nil, run)
	}
}

func withRun(args []string, run runCommand) []string {
	result := make([]string, 0, len(args)+1+len(run.args))
	result = append(result, args...)
	result = append(result, run.program)
	result = append(result, run.args...)
	return result
}

func shellQuote(value string) string {
	safe := value != ""
	if safe {
		for i := 0; i < len(value); i++ {
			character := value[i]
			if !isASCIIAlphanumeric(character) && !strings.ContainsRune("-_./:=@%+,", rune(character)) {
				safe = false
				break
			}
		}
	}

	if safe {
		return value
	}

	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func isASCIIAlphanumeric(character byte) bool {
	return (character >= 'a' && character <= 'z') ||
		(character >= 'A' && character <= 'Z') ||
		(character >= '0' && character <= '9')
}

func helpScriptPath() (string, bool) {
	if executable, err := os.Executable(); err == nil {
		script := filepath.Join(filepath.Dir(executable), "opencode-voice-help")
		if info, err := os.Stat(script); err == nil && info.Mode().IsRegular() {
			return script, true
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		script := filepath.Join(home, ".local", "bin", "opencode-voice-help")
		if info, err := os.Stat(script); err == nil && info.Mode().IsRegular() {
			return script, true
		}
	}

	return "", false
}

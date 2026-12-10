package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

const version = "0.7.0"

// After the wake phrase, listen this long for an optional command. If nothing
// is heard, open OpenCode normally.
const (
	listenWindow     = 5 * time.Second
	wakeEchoGuard    = 300 * time.Millisecond
	openMiniGrace    = 1 * time.Second
	openSilenceGrace = 500 * time.Millisecond
	pendingHistory   = 2 * time.Second
	stopCooldown     = 1 * time.Second
	openVoiceRMS     = 0.005
	audioChunk       = 1600 // 100 ms at 16 kHz
)

const usage = `opencode-voice - launch or control OpenCode with your voice

VOICE COMMANDS:
    "Hey, OpenCode"             Listen for 5 seconds, then cancel if no command is heard
    "Hey, OpenCode, open"       Open OpenCode
    "Hey, OpenCode, open mini"  Run opencode mini
    "Hey, OpenCode, mini"       Run opencode mini
    "Hey, OpenCode, open ChatGPT"  Open ChatGPT in Firefox
    "Hey, OpenCode, open Claude"   Open Claude in Firefox
    "Hey, OpenCode, continue"   Resume the last session (opencode --continue)
    "Hey, OpenCode, resume"     Alias for continue
    "Hey, OpenCode, stop"       Interrupt the active OpenCode response
    "Hey, OpenCode, help"       Show the voice command help in a new terminal
    "Hey, OpenCode, never mind"  Cancel the countdown and do nothing

USAGE:
    opencode-voice [OPTIONS]

OPTIONS:
    --model-dir <DIR>   Directory containing the sherpa-onnx KWS model
    --device <NAME>     Input device name (case-insensitive substring)
    --terminal <NAME>   Terminal emulator to use (default: auto-detect)
    --threshold <0-1>   Keyword confidence threshold (default: 0.15)
    --energy-gate <RMS> Skip wake decoding below this RMS (0 disables, default: 0.003)
    --cooldown <SECS>   Ignore repeated launches for this long (default: 4)
    --wav <FILE>        Test a WAV file instead of listening to the microphone
    --dry-run           Detect and log, but do not launch a terminal or browser
    --list-devices      List available audio input devices and exit
    -h, --help          Print this help and exit
    -V, --version       Print the version and exit

ENVIRONMENT:
    XDG_DATA_HOME       Used to find the default model directory
    OPENCODE_VOICE_TERMINAL
                        Preferred terminal emulator; same names as --terminal

The microphone audio never leaves this machine. The wake-word model runs
entirely offline through sherpa-onnx.
`

type commandKind int

const (
	commandRun commandKind = iota
	commandListDevices
	commandHelp
	commandVersion
)

type command struct {
	kind   commandKind
	config Config
}

type Config struct {
	ModelDir   string
	Device     *string
	Terminal   *string
	Threshold  float32
	EnergyGate float32
	Cooldown   time.Duration
	Wav        string
	DryRun     bool
}

func defaultConfig() Config {
	return Config{
		ModelDir:   defaultModelDir(),
		Threshold:  0.15,
		EnergyGate: 0.003,
		Cooldown:   4 * time.Second,
	}
}

func defaultModelDir() string {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dataHome = filepath.Join(home, ".local", "share")
		} else {
			dataHome = "."
		}
	}

	return filepath.Join(dataHome, "opencode-voice", "models",
		"sherpa-onnx-kws-zipformer-gigaspeech-3.3M-2024-01-01")
}

func parseArgs(args []string) (command, error) {
	cfg := defaultConfig()

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			return command{kind: commandHelp}, nil
		case "-V", "--version":
			return command{kind: commandVersion}, nil
		case "--list-devices":
			return command{kind: commandListDevices}, nil
		case "--dry-run":
			cfg.DryRun = true
		case "--model-dir":
			value, err := nextValue(args, &i, "--model-dir")
			if err != nil {
				return command{}, err
			}
			cfg.ModelDir = value
		case "--device":
			value, err := nextValue(args, &i, "--device")
			if err != nil {
				return command{}, err
			}
			cfg.Device = &value
		case "--terminal":
			value, err := nextValue(args, &i, "--terminal")
			if err != nil {
				return command{}, err
			}
			if strings.EqualFold(value, "auto") {
				cfg.Terminal = nil
			} else {
				cfg.Terminal = &value
			}
		case "--threshold":
			value, err := nextValue(args, &i, "--threshold")
			if err != nil {
				return command{}, err
			}
			cfg.Threshold, err = parseThreshold(value)
			if err != nil {
				return command{}, err
			}
		case "--energy-gate":
			value, err := nextValue(args, &i, "--energy-gate")
			if err != nil {
				return command{}, err
			}
			cfg.EnergyGate, err = parseEnergyGate(value)
			if err != nil {
				return command{}, err
			}
		case "--cooldown":
			value, err := nextValue(args, &i, "--cooldown")
			if err != nil {
				return command{}, err
			}
			cfg.Cooldown, err = parseCooldown(value)
			if err != nil {
				return command{}, err
			}
		case "--wav":
			value, err := nextValue(args, &i, "--wav")
			if err != nil {
				return command{}, err
			}
			cfg.Wav = value
		default:
			return command{}, fmt.Errorf("unknown argument: %s", args[i])
		}
	}

	return command{kind: commandRun, config: cfg}, nil
}

func nextValue(args []string, index *int, flag string) (string, error) {
	*index = *index + 1
	if *index >= len(args) {
		return "", fmt.Errorf("%s requires a value", flag)
	}
	return args[*index], nil
}

func parseThreshold(value string) (float32, error) {
	threshold, err := strconv.ParseFloat(value, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid threshold: %s", value)
	}
	if threshold < 0 || threshold > 1 {
		return 0, fmt.Errorf("threshold must be between 0 and 1: %s", value)
	}
	return float32(threshold), nil
}

func parseEnergyGate(value string) (float32, error) {
	threshold, err := strconv.ParseFloat(value, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid energy gate: %s", value)
	}
	if threshold < 0 || threshold > 1 {
		return 0, fmt.Errorf("energy gate must be between 0 and 1: %s", value)
	}
	return float32(threshold), nil
}

func parseCooldown(value string) (time.Duration, error) {
	seconds, err := strconv.ParseFloat(value, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid cooldown: %s", value)
	}
	if seconds < 0 || seconds > 60 {
		return 0, fmt.Errorf("cooldown must be between 0 and 60 seconds: %s", value)
	}
	return time.Duration(seconds * float64(time.Second)), nil
}

func main() {
	cmd, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n\n%s", err, usage)
		os.Exit(2)
	}

	switch cmd.kind {
	case commandHelp:
		fmt.Print(usage)
	case commandVersion:
		fmt.Printf("opencode-voice %s\n", version)
	case commandListDevices:
		if err := ListDevices(); err != nil {
			fail(err)
		}
	case commandRun:
		if err := run(cmd.config); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}

// listener tracks the five-second listening window and the optional pending
// OPEN command. It replaces the individual Option/Instant variables that the
// previous implementation kept in the main loop.
type listener struct {
	active          bool
	until           time.Time
	notice          *ListeningNotice
	ignoreOpenUntil time.Time
	pendingOpen     bool
	pendingOpenAt   time.Time
	pendingSilence  time.Time
	history         []float32
}

func (l *listener) stopNotice() {
	if l.notice != nil {
		l.notice.Cancel()
		l.notice = nil
	}
}

// finish ends the listening window and clears all command state.
func (l *listener) finish() {
	l.stopNotice()
	l.active = false
	l.until = time.Time{}
	l.ignoreOpenUntil = time.Time{}
	l.pendingOpen = false
	l.pendingOpenAt = time.Time{}
	l.pendingSilence = time.Time{}
	l.history = l.history[:0]
}

func run(cfg Config) error {
	if cfg.Wav != "" {
		return runWav(cfg)
	}

	logf("loading wake-word model from %s", cfg.ModelDir)
	capture, err := OpenCapture(cfg.Device)
	if err != nil {
		return err
	}
	defer capture.Close()

	detector, err := NewDetector(cfg.ModelDir, cfg.Threshold, capture.SampleRate())
	if err != nil {
		return err
	}
	defer detector.Close()

	gate := NewWakeGate(capture.SampleRate(), cfg.EnergyGate)

	gateStatus := "off"
	if cfg.EnergyGate > 0 {
		gateStatus = fmt.Sprintf("%.3f", cfg.EnergyGate)
	}
	logf("ready | device: %s | input: %d Hz | threshold: %.2f | gate: %s | listening for \"Hey, OpenCode\"",
		capture.DeviceName(), capture.SampleRate(), cfg.Threshold, gateStatus)

	buffer := make([]float32, audioChunk)
	var state listener
	sampleRate := capture.SampleRate()

	for {
		count := capture.Read(buffer)

		if count > 0 {
			chunk := buffer[:count]

			if state.active {
				if !state.pendingOpen {
					state.history = pushPendingHistory(state.history, chunk, sampleRate)
				}

				if detector.AcceptMini(sampleRate, chunk) {
					state.finish()
					logf("command detected: MINI (mini)")
					executeAndCooldown(VoiceMini, &cfg, detector, capture, buffer)
					continue
				}

				if state.pendingOpen {
					if cmd, ok := detector.AcceptPending(sampleRate, chunk); ok {
						state.finish()
						logf("command detected: %s (%s)", commandLabel(cmd), commandName(cmd))
						executeAndCooldown(cmd, &cfg, detector, capture, buffer)
						continue
					}
					if audioRMS(chunk) > openVoiceRMS {
						state.pendingSilence = time.Now().Add(openSilenceGrace)
					}
				} else if cmd, keyword, ok := detector.AcceptCommand(sampleRate, chunk); ok {
					if cmd == VoiceOpen && !state.ignoreOpenUntil.IsZero() &&
						time.Now().Before(state.ignoreOpenUntil) {
						logf("ignored OPEN from the wake phrase; still listening")
						continue
					}

					if cmd == VoiceOpen {
						state.pendingOpen = true
						state.pendingOpenAt = time.Now().Add(openMiniGrace)
						state.pendingSilence = time.Now().Add(openSilenceGrace)
						detector.ResetPending()

						if pending, ok := detector.AcceptPending(sampleRate, state.history); ok {
							state.finish()
							logf("command detected: %s (%s)", commandLabel(pending), commandName(pending))
							executeAndCooldown(pending, &cfg, detector, capture, buffer)
							continue
						}

						state.history = state.history[:0]
						if audioRMS(chunk) > openVoiceRMS {
							state.pendingSilence = time.Now().Add(openSilenceGrace)
						}
						logf("OPEN heard; waiting briefly for MINI, ChatGPT, or Claude")
						continue
					}

					state.finish()
					logf("command detected: %s (%s)", keyword, commandName(cmd))
					executeAndCooldown(cmd, &cfg, detector, capture, buffer)
					continue
				}
			} else {
				switch action, samples := gate.Filter(chunk); action {
				case gateSkip:
				case gateDeactivate:
					detector.ResetWake()
				case gateFeed:
					if detection, ok := detector.AcceptWake(sampleRate, samples); ok {
						logf("wake phrase detected: %s | listening for %d seconds",
							detection.Keyword, int(listenWindow.Seconds()))

						state.active = true
						state.until = time.Now().Add(listenWindow)
						state.notice = StartListeningNotice(int(listenWindow.Seconds()))
						state.ignoreOpenUntil = time.Now().Add(wakeEchoGuard)
						state.pendingOpen = false
						state.pendingOpenAt = time.Time{}
						state.pendingSilence = time.Time{}
						state.history = state.history[:0]
						detector.ResetCommand()
						detector.ResetMini()
						detector.ResetPending()
						gate.Reset()

						// The Go bindings do not expose per-token timestamps, so the
						// post-wake audio replay used by the earlier version is not
						// available here. Commands spoken immediately after the wake
						// phrase are still picked up by the five-second window.
					}
				}
			}
		}

		now := time.Now()
		openDue := state.pendingOpen && !now.Before(state.pendingOpenAt)
		silenceDue := !state.pendingSilence.IsZero() && !now.Before(state.pendingSilence)
		if openDue || silenceDue {
			state.finish()
			logf("command detected: OPEN (open)")
			executeAndCooldown(VoiceOpen, &cfg, detector, capture, buffer)
			continue
		}

		if state.active && !now.Before(state.until) {
			state.finish()
			detector.ResetCommand()
			logf("no command within %d seconds; canceled", int(listenWindow.Seconds()))
			continue
		}

		if count == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func executeAndCooldown(cmd VoiceCommand, cfg *Config, detector *Detector, capture *Capture, buffer []float32) {
	cooldown := execute(cmd, cfg)

	detector.ResetAll()
	capture.Drain(buffer)

	if cooldown > 0 {
		time.Sleep(cooldown)
		capture.Drain(buffer)
	}
}

func execute(cmd VoiceCommand, cfg *Config) time.Duration {
	switch cmd {
	case VoiceWake:
		logf("wake phrase without a command; canceled")
		return 0
	case VoiceOpen:
		launch(LaunchNew, cfg)
		return cfg.Cooldown
	case VoiceMini:
		launch(LaunchMini, cfg)
		return cfg.Cooldown
	case VoiceChatGpt:
		launch(LaunchChatGpt, cfg)
		return cfg.Cooldown
	case VoiceClaude:
		launch(LaunchClaude, cfg)
		return cfg.Cooldown
	case VoiceContinue:
		launch(LaunchContinue, cfg)
		return cfg.Cooldown
	case VoiceHelp:
		launch(LaunchHelp, cfg)
		return cfg.Cooldown
	case VoiceStop:
		stop(cfg)
		return stopCooldown
	case VoiceNeverMind:
		logf("never mind: canceled the listening window")
		return 0
	}

	return 0
}

func launch(mode LaunchMode, cfg *Config) {
	action := launchAction(mode)

	if cfg.DryRun {
		logf("dry run: would %s", action)
		return
	}

	terminal, err := Launch(mode, cfg.Terminal)
	if err != nil {
		logf("%v", err)
		return
	}
	logf("launched %s via %s", action, terminal)
}

func launchAction(mode LaunchMode) string {
	switch mode {
	case LaunchNew:
		return "open OpenCode"
	case LaunchMini:
		return "open OpenCode mini"
	case LaunchChatGpt:
		return "open ChatGPT in Firefox"
	case LaunchClaude:
		return "open Claude in Firefox"
	case LaunchContinue:
		return "open OpenCode with --continue"
	case LaunchHelp:
		return "open the voice command help"
	}
	return ""
}

func stop(cfg *Config) {
	if cfg.DryRun {
		logf("dry run: would interrupt active OpenCode sessions")
		return
	}

	report, err := StopActiveSessions()
	if err != nil {
		logf("stop failed: %v", err)
		return
	}

	if report.Active == 0 {
		logf("stop: no active OpenCode response")
		return
	}

	logf("stop: interrupted %d/%d active session(s)", report.Interrupted, report.Active)
	for _, err := range report.Errors {
		logf("stop: %s", err)
	}
}

func runWav(cfg Config) error {
	wave := sherpa.ReadWave(cfg.Wav)
	if wave == nil {
		return fmt.Errorf("could not read WAV file: %s", cfg.Wav)
	}

	sampleRate := uint32(wave.SampleRate)
	if sampleRate == 0 {
		return errors.New("WAV file has an invalid sample rate")
	}

	detector, err := NewDetector(cfg.ModelDir, cfg.Threshold, sampleRate)
	if err != nil {
		return err
	}
	defer detector.Close()

	samples := make([]float32, 0, len(wave.Samples)+int(sampleRate)*(int(listenWindow.Seconds())+1))
	samples = append(samples, wave.Samples...)
	samples = append(samples, make([]float32, int(sampleRate)*(int(listenWindow.Seconds())+1))...)

	var elapsed time.Duration
	var listeningUntil time.Duration
	listening := false
	wakeKeyword := ""
	pendingOpen := false
	var pendingOpenAt time.Duration
	pendingSilenceSet := false
	var pendingSilenceAt time.Duration
	var history []float32

	for offset := 0; offset < len(samples); offset += audioChunk {
		end := offset + audioChunk
		if end > len(samples) {
			end = len(samples)
		}
		chunk := samples[offset:end]

		if listening {
			if !pendingOpen {
				history = pushPendingHistory(history, chunk, sampleRate)
			}

			if detector.AcceptMini(sampleRate, chunk) {
				fmt.Println("detected: MINI (mini)")
				return nil
			}

			if pendingOpen {
				if cmd, ok := detector.AcceptPending(sampleRate, chunk); ok {
					fmt.Printf("detected: %s (%s)\n", commandLabel(cmd), commandName(cmd))
					return nil
				}
				if audioRMS(chunk) > openVoiceRMS {
					pendingSilenceSet = true
					pendingSilenceAt = elapsed + openSilenceGrace
				}
			} else if cmd, keyword, ok := detector.AcceptCommand(sampleRate, chunk); ok {
				if cmd == VoiceOpen {
					pendingOpen = true
					pendingOpenAt = elapsed + openMiniGrace
					pendingSilenceSet = true
					pendingSilenceAt = elapsed + openSilenceGrace
					detector.ResetPending()

					if pending, ok := detector.AcceptPending(sampleRate, history); ok {
						fmt.Printf("detected: %s (%s)\n", commandLabel(pending), commandName(pending))
						return nil
					}

					history = history[:0]
					if audioRMS(chunk) > openVoiceRMS {
						pendingSilenceAt = elapsed + openSilenceGrace
					}
					logf("open detected; waiting briefly for mini, ChatGPT, or Claude")
				} else {
					fmt.Printf("detected: %s (%s)\n", keyword, commandName(cmd))
					return nil
				}
			}
		} else if detection, ok := detector.AcceptWake(sampleRate, chunk); ok {
			fmt.Printf("detected: %s (listening)\n", detection.Keyword)
			wakeKeyword = detection.Keyword
			listening = true
			listeningUntil = elapsed + listenWindow
			pendingOpen = false
			pendingSilenceSet = false
			history = history[:0]
			detector.ResetCommand()
			detector.ResetMini()
			detector.ResetPending()
		}

		elapsed += time.Duration(float64(len(chunk)) / float64(sampleRate) * float64(time.Second))

		openDue := (pendingSilenceSet && elapsed >= pendingSilenceAt) ||
			(pendingOpen && elapsed >= pendingOpenAt)
		if openDue {
			fmt.Println("detected: OPEN (open)")
			return nil
		}

		if listening && elapsed >= listeningUntil {
			fmt.Printf("detected: %s (canceled after 5s)\n", wakeKeyword)
			return nil
		}
	}

	fmt.Println("no keyword detected")
	return nil
}

func commandName(cmd VoiceCommand) string {
	switch cmd {
	case VoiceWake:
		return "listen"
	case VoiceOpen:
		return "open"
	case VoiceMini:
		return "mini"
	case VoiceChatGpt:
		return "chatgpt"
	case VoiceClaude:
		return "claude"
	case VoiceContinue:
		return "continue"
	case VoiceStop:
		return "stop"
	case VoiceHelp:
		return "help"
	case VoiceNeverMind:
		return "never mind"
	}
	return ""
}

func commandLabel(cmd VoiceCommand) string {
	switch cmd {
	case VoiceWake:
		return "WAKE"
	case VoiceOpen:
		return "OPEN"
	case VoiceMini:
		return "MINI"
	case VoiceChatGpt:
		return "CHATGPT"
	case VoiceClaude:
		return "CLAUDE"
	case VoiceContinue:
		return "CONTINUE"
	case VoiceStop:
		return "STOP"
	case VoiceHelp:
		return "HELP"
	case VoiceNeverMind:
		return "NEVER MIND"
	}
	return ""
}

func pushPendingHistory(history []float32, samples []float32, sampleRate uint32) []float32 {
	maxSamples := int(float64(sampleRate) * pendingHistory.Seconds())
	history = append(history, samples...)
	if len(history) > maxSamples {
		excess := len(history) - maxSamples
		copy(history, history[excess:])
		history = history[:maxSamples]
	}
	return history
}

func audioRMS(samples []float32) float32 {
	if len(samples) == 0 {
		return 0
	}

	var sum float32
	for _, sample := range samples {
		sum += sample * sample
	}
	return float32(math.Sqrt(float64(sum / float32(len(samples)))))
}

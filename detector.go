package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

// The wake stream only contains the wake phrase. The command stream is fed
// only during the five-second listening window, so short words such as "open"
// cannot trigger inside "OpenCode".
const wakeKeywords = `▁HE Y ▁O P EN ▁CO DE
▁HE Y ▁O P EN CO DE
▁HE Y ▁O P EN ▁CO AT
▁HE Y ▁O P EN ▁CO DER
`

// Command words use per-keyword thresholds. "help" is a single short token and
// needs a slightly lower threshold than the longer commands.
const commandKeywords = `▁O P EN #0.15
▁O P EN ▁MIN I #0.05
▁MIN I #0.05
▁O P EN ▁CHA T G P T #0.05
▁O P EN ▁CHA T ▁G P T #0.05
▁O P EN ▁CHA T ▁G P #0.05
▁CHA T G P T #0.08
▁CHA T ▁G P T #0.08
▁CHA T ▁G P #0.08
▁O P EN ▁C LA U DE #0.05
▁C LA #0.05
▁CON T IN U E #0.15
▁RE S U ME #0.15
▁ST O P #0.15
▁HELP #0.08
▁NEVER ▁MIN D #0.10
▁NE VER ▁MIN D #0.10
`

const miniKeywords = "▁MIN I #0.05\n"

// Used only after the OPEN command has been heard. Short prefixes let "open
// mini", "open ChatGPT", and "open Claude" resolve before the plain OPEN
// timeout.
const pendingKeywords = `▁MIN #0.05
▁CHA #0.05
▁CHA T #0.05
▁C LA #0.05
▁C L O #0.05
`

const (
	encoderFile = "encoder-epoch-12-avg-2-chunk-16-left-64.onnx"
	decoderFile = "decoder-epoch-12-avg-2-chunk-16-left-64.onnx"
	joinerFile  = "joiner-epoch-12-avg-2-chunk-16-left-64.onnx"
	tokensFile  = "tokens.txt"
)

type VoiceCommand int

const (
	VoiceWake VoiceCommand = iota
	VoiceOpen
	VoiceMini
	VoiceChatGpt
	VoiceClaude
	VoiceContinue
	VoiceStop
	VoiceHelp
	VoiceNeverMind
)

type Detection struct {
	Command  VoiceCommand
	Keyword  string
	WakeTail []float32
}

type Detector struct {
	spotter       *sherpa.KeywordSpotter
	wakeStream    *sherpa.OnlineStream
	commandStream *sherpa.OnlineStream
	miniStream    *sherpa.OnlineStream
	pendingStream *sherpa.OnlineStream
	sampleRate    uint32
}

func NewDetector(modelDir string, threshold float32, sampleRate uint32) (*Detector, error) {
	encoder, err := modelFile(modelDir, encoderFile)
	if err != nil {
		return nil, err
	}
	decoder, err := modelFile(modelDir, decoderFile)
	if err != nil {
		return nil, err
	}
	joiner, err := modelFile(modelDir, joinerFile)
	if err != nil {
		return nil, err
	}
	tokens, err := modelFile(modelDir, tokensFile)
	if err != nil {
		return nil, err
	}

	config := sherpa.KeywordSpotterConfig{}
	config.FeatConfig.SampleRate = 16000
	config.FeatConfig.FeatureDim = 80
	config.ModelConfig.Transducer.Encoder = encoder
	config.ModelConfig.Transducer.Decoder = decoder
	config.ModelConfig.Transducer.Joiner = joiner
	config.ModelConfig.Tokens = tokens
	// This specific model is a streaming Zipformer2 transducer. Telling
	// sherpa-onnx avoids its model-type probing and duplicate load.
	config.ModelConfig.ModelType = "zipformer2"
	config.ModelConfig.NumThreads = 1
	config.ModelConfig.Provider = "cpu"
	config.KeywordsBuf = wakeKeywords
	config.KeywordsBufSize = len(wakeKeywords)
	config.KeywordsScore = 1.0
	config.KeywordsThreshold = threshold

	spotter := sherpa.NewKeywordSpotter(&config)
	if spotter == nil {
		return nil, fmt.Errorf("could not create the keyword spotter from %s", modelDir)
	}

	if sampleRate < 8000 {
		sampleRate = 8000
	}

	return &Detector{
		spotter:       spotter,
		wakeStream:    sherpa.NewKeywordStream(spotter),
		commandStream: sherpa.NewKeywordStreamWithKeywords(spotter, commandKeywords),
		miniStream:    sherpa.NewKeywordStreamWithKeywords(spotter, miniKeywords),
		pendingStream: sherpa.NewKeywordStreamWithKeywords(spotter, pendingKeywords),
		sampleRate:    sampleRate,
	}, nil
}

// AcceptWake feeds audio to the always-on wake stream. On a wake phrase it
// returns the detected keyword.
//
// The previous implementation also replayed the audio that followed the wake
// phrase into the command stream, using per-token timestamps from the
// recognizer. The Go bindings only expose the keyword string, so that replay
// is skipped here; the five-second listening window still catches commands
// spoken immediately after the wake phrase.
func (d *Detector) AcceptWake(sampleRate uint32, samples []float32) (Detection, bool) {
	if len(samples) == 0 {
		return Detection{}, false
	}

	d.wakeStream.AcceptWaveform(int(sampleRate), samples)

	for d.spotter.IsReady(d.wakeStream) {
		d.spotter.Decode(d.wakeStream)
		result := d.spotter.GetResult(d.wakeStream)
		if result == nil || result.Keyword == "" {
			continue
		}

		d.spotter.Reset(d.wakeStream)
		return Detection{Command: VoiceWake, Keyword: result.Keyword}, true
	}

	return Detection{}, false
}

// AcceptCommand feeds audio to the command stream. The caller should only call
// this while the listening window is active.
func (d *Detector) AcceptCommand(sampleRate uint32, samples []float32) (VoiceCommand, string, bool) {
	if len(samples) == 0 {
		return 0, "", false
	}

	d.commandStream.AcceptWaveform(int(sampleRate), samples)

	for d.spotter.IsReady(d.commandStream) {
		d.spotter.Decode(d.commandStream)
		result := d.spotter.GetResult(d.commandStream)
		if result == nil || result.Keyword == "" {
			continue
		}

		command, ok := classifyCommand(result.Keyword)
		d.spotter.Reset(d.commandStream)
		if !ok {
			return 0, "", false
		}
		return command, result.Keyword, true
	}

	return 0, "", false
}

func (d *Detector) ResetWake() {
	d.spotter.Reset(d.wakeStream)
}

func (d *Detector) ResetCommand() {
	d.spotter.Reset(d.commandStream)
}

// AcceptMini feeds audio to the dedicated mini stream. This runs for the whole
// listening window so a standalone "mini" is detected even when its start falls
// inside replayed audio.
func (d *Detector) AcceptMini(sampleRate uint32, samples []float32) bool {
	if len(samples) == 0 {
		return false
	}

	d.miniStream.AcceptWaveform(int(sampleRate), samples)

	for d.spotter.IsReady(d.miniStream) {
		d.spotter.Decode(d.miniStream)
		result := d.spotter.GetResult(d.miniStream)
		if result == nil || result.Keyword == "" {
			continue
		}

		// Per-stream keyword lists can still see the configured wake words.
		// Ignore anything that is not the mini command.
		if !strings.EqualFold(result.Keyword, "MINI") {
			d.spotter.Reset(d.miniStream)
			return false
		}

		d.spotter.Reset(d.miniStream)
		return true
	}

	return false
}

// AcceptPending feeds the short prefix stream used only while an OPEN command
// is waiting to see whether the speaker continues with "mini", "ChatGPT", or
// "Claude".
func (d *Detector) AcceptPending(sampleRate uint32, samples []float32) (VoiceCommand, bool) {
	if len(samples) == 0 {
		return 0, false
	}

	d.pendingStream.AcceptWaveform(int(sampleRate), samples)

	for d.spotter.IsReady(d.pendingStream) {
		d.spotter.Decode(d.pendingStream)
		result := d.spotter.GetResult(d.pendingStream)
		if result == nil || result.Keyword == "" {
			continue
		}

		command, ok := pendingCommandForKeyword(result.Keyword)
		d.spotter.Reset(d.pendingStream)
		return command, ok
	}

	return 0, false
}

func (d *Detector) ResetMini() {
	d.spotter.Reset(d.miniStream)
}

func (d *Detector) ResetPending() {
	d.spotter.Reset(d.pendingStream)
}

func (d *Detector) ResetAll() {
	d.ResetWake()
	d.ResetCommand()
	d.ResetMini()
	d.ResetPending()
}

func (d *Detector) Close() {
	if d.pendingStream != nil {
		sherpa.DeleteOnlineStream(d.pendingStream)
		d.pendingStream = nil
	}
	if d.miniStream != nil {
		sherpa.DeleteOnlineStream(d.miniStream)
		d.miniStream = nil
	}
	if d.commandStream != nil {
		sherpa.DeleteOnlineStream(d.commandStream)
		d.commandStream = nil
	}
	if d.wakeStream != nil {
		sherpa.DeleteOnlineStream(d.wakeStream)
		d.wakeStream = nil
	}
	if d.spotter != nil {
		sherpa.DeleteKeywordSpotter(d.spotter)
		d.spotter = nil
	}
}

func normalizeKeyword(keyword string) string {
	var builder strings.Builder
	builder.Grow(len(keyword))
	for i := 0; i < len(keyword); i++ {
		character := keyword[i]
		if character >= 'a' && character <= 'z' {
			builder.WriteByte(character)
		} else if character >= 'A' && character <= 'Z' {
			builder.WriteByte(character + ('a' - 'A'))
		}
	}
	return builder.String()
}

func pendingCommandForKeyword(keyword string) (VoiceCommand, bool) {
	switch normalizeKeyword(keyword) {
	case "min":
		return VoiceMini, true
	case "cha", "chat":
		return VoiceChatGpt, true
	case "cla", "clo":
		return VoiceClaude, true
	default:
		return 0, false
	}
}

func classifyCommand(keyword string) (VoiceCommand, bool) {
	switch normalizeKeyword(keyword) {
	case "open":
		return VoiceOpen, true
	case "openmini", "mini":
		return VoiceMini, true
	case "openchatgpt", "chatgp", "chatgpt":
		return VoiceChatGpt, true
	case "openclaude", "claude":
		return VoiceClaude, true
	case "continue", "resume":
		return VoiceContinue, true
	case "stop":
		return VoiceStop, true
	case "help":
		return VoiceHelp, true
	case "nevermind":
		return VoiceNeverMind, true
	default:
		return 0, false
	}
}

func modelFile(modelDir string, name string) (string, error) {
	path := filepath.Join(modelDir, name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("missing model file: %s\nRun install.sh to download the wake-word model.", path)
	}
	return path, nil
}

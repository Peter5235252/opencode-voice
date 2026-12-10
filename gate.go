package main

// gateAction is the result of filtering one audio chunk through the wake-word
// energy gate.
type gateAction int

const (
	// gateSkip means quiet audio was dropped.
	gateSkip gateAction = iota
	// gateDeactivate means the stream has been quiet long enough to reset the
	// wake detector.
	gateDeactivate
	// gateFeed means audio should be fed to the wake detector.
	gateFeed
)

// WakeGate is a tiny RMS gate in front of the always-on keyword spotter. It
// keeps a short preroll so the beginning of a word is not clipped, and keeps
// decoding for a second of silence so pauses inside a phrase do not split it.
type WakeGate struct {
	threshold    float32
	preroll      []float32
	prerollCap   int
	quietSamples int
	quietLimit   int
	active       bool
}

func NewWakeGate(sampleRate uint32, threshold float32) *WakeGate {
	if sampleRate < 8000 {
		sampleRate = 8000
	}

	return &WakeGate{
		threshold:  threshold,
		preroll:    make([]float32, 0, sampleRate/2),
		prerollCap: int(sampleRate / 2),
		quietLimit: int(sampleRate),
	}
}

func (g *WakeGate) Filter(samples []float32) (gateAction, []float32) {
	if len(samples) == 0 {
		return gateSkip, nil
	}

	if g.threshold <= 0 {
		return gateFeed, samples
	}

	rms := audioRMS(samples)

	if !g.active {
		if rms < g.threshold {
			g.pushPreroll(samples)
			return gateSkip, nil
		}

		g.active = true
		g.quietSamples = 0

		audio := make([]float32, 0, len(g.preroll)+len(samples))
		audio = append(audio, g.preroll...)
		audio = append(audio, samples...)
		g.preroll = g.preroll[:0]
		return gateFeed, audio
	}

	if rms >= g.threshold {
		g.quietSamples = 0
	} else {
		g.quietSamples += len(samples)
	}

	if g.quietSamples >= g.quietLimit {
		g.Reset()
		return gateDeactivate, nil
	}

	return gateFeed, samples
}

func (g *WakeGate) Reset() {
	g.active = false
	g.quietSamples = 0
	g.preroll = g.preroll[:0]
}

func (g *WakeGate) pushPreroll(samples []float32) {
	g.preroll = append(g.preroll, samples...)
	if len(g.preroll) > g.prerollCap {
		excess := len(g.preroll) - g.prerollCap
		copy(g.preroll, g.preroll[excess:])
		g.preroll = g.preroll[:g.prerollCap]
	}
}

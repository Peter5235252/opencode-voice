package main

import "testing"

func TestQuietAudioIsSkipped(t *testing.T) {
	gate := NewWakeGate(16000, 0.01)
	action, _ := gate.Filter(make([]float32, 1600))
	if action != gateSkip {
		t.Errorf("action = %v, want skip", action)
	}
}

func TestSpeechPrerollIsReplayed(t *testing.T) {
	gate := NewWakeGate(16000, 0.01)
	if action, _ := gate.Filter(make([]float32, 1600)); action != gateSkip {
		t.Fatalf("quiet preroll should be skipped, got %v", action)
	}

	loud := make([]float32, 1600)
	for i := range loud {
		loud[i] = 0.5
	}

	action, audio := gate.Filter(loud)
	if action != gateFeed {
		t.Fatalf("action = %v, want feed", action)
	}
	if len(audio) != 3200 {
		t.Fatalf("audio length = %d, want 3200", len(audio))
	}
	if audio[0] != 0 {
		t.Errorf("audio[0] = %v, want 0", audio[0])
	}
	if audio[3199] != 0.5 {
		t.Errorf("audio[3199] = %v, want 0.5", audio[3199])
	}
}

func TestSilenceAfterSpeechDeactivates(t *testing.T) {
	gate := NewWakeGate(16000, 0.01)

	loud := make([]float32, 1600)
	for i := range loud {
		loud[i] = 0.5
	}
	if action, _ := gate.Filter(loud); action != gateFeed {
		t.Fatalf("first loud chunk should feed, got %v", action)
	}

	for i := 0; i < 9; i++ {
		if action, _ := gate.Filter(make([]float32, 1600)); action != gateFeed {
			t.Fatalf("quiet chunk %d = %v, want feed", i, action)
		}
	}

	if action, _ := gate.Filter(make([]float32, 1600)); action != gateDeactivate {
		t.Errorf("action = %v, want deactivate", action)
	}
	if action, _ := gate.Filter(make([]float32, 1600)); action != gateSkip {
		t.Errorf("action after deactivate = %v, want skip", action)
	}
}

func TestZeroThresholdDisablesTheGate(t *testing.T) {
	gate := NewWakeGate(16000, 0)
	if action, _ := gate.Filter(make([]float32, 1600)); action != gateFeed {
		t.Errorf("zero-threshold gate should feed, got %v", action)
	}
}

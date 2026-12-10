package main

import (
	"slices"
	"testing"
)

func TestParsesActiveSessions(t *testing.T) {
	response := []byte(`{"data":{"ses_a":{"type":"running"},"ses_b":{"type":"running"}}}`)
	sessions, err := parseActiveSessions(response)
	if err != nil {
		t.Fatalf("valid response: %v", err)
	}
	slices.Sort(sessions)
	want := []string{"ses_a", "ses_b"}
	if !slices.Equal(sessions, want) {
		t.Errorf("sessions = %v, want %v", sessions, want)
	}
}

func TestParsesEmptyActiveSessions(t *testing.T) {
	sessions, err := parseActiveSessions([]byte(`{"data":{}}`))
	if err != nil {
		t.Fatalf("valid response: %v", err)
	}
	if len(sessions) != 0 {
		t.Errorf("sessions = %v, want empty", sessions)
	}
}

func TestRejectsInvalidActiveSessionResponse(t *testing.T) {
	if _, err := parseActiveSessions([]byte(`{"oops":true}`)); err == nil {
		t.Error("missing data map should fail")
	}
	if _, err := parseActiveSessions([]byte("not json")); err == nil {
		t.Error("invalid JSON should fail")
	}
}

func TestParsesInterruptResults(t *testing.T) {
	if !parseInterrupted([]byte(`{"interrupted":true}`)) {
		t.Error("interrupted true should parse")
	}
	if parseInterrupted([]byte(`{"interrupted":false}`)) {
		t.Error("interrupted false should parse as false")
	}
	if parseInterrupted([]byte("not json")) {
		t.Error("invalid JSON should parse as false")
	}
}

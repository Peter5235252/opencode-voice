package main

import (
	"testing"
	"time"
)

func TestParsesDefaults(t *testing.T) {
	cmd, err := parseArgs(nil)
	if err != nil {
		t.Fatalf("default config should parse: %v", err)
	}
	if cmd.kind != commandRun {
		t.Fatalf("expected run command, got %v", cmd.kind)
	}

	cfg := cmd.config
	if cfg.Threshold != 0.15 {
		t.Errorf("threshold = %v, want 0.15", cfg.Threshold)
	}
	if cfg.EnergyGate != 0.003 {
		t.Errorf("energy gate = %v, want 0.003", cfg.EnergyGate)
	}
	if cfg.Cooldown != 4*time.Second {
		t.Errorf("cooldown = %v, want 4s", cfg.Cooldown)
	}
	if cfg.Device != nil || cfg.Terminal != nil || cfg.Wav != "" || cfg.DryRun {
		t.Errorf("unexpected non-default fields: %+v", cfg)
	}
}

func TestParsesOverrides(t *testing.T) {
	cmd, err := parseArgs([]string{
		"--device", "USB Mic",
		"--terminal", "alacritty",
		"--threshold", "0.25",
		"--energy-gate", "0.01",
		"--cooldown", "2.5",
		"--dry-run",
	})
	if err != nil {
		t.Fatalf("config should parse: %v", err)
	}

	cfg := cmd.config
	if cfg.Device == nil || *cfg.Device != "USB Mic" {
		t.Errorf("device = %v, want USB Mic", cfg.Device)
	}
	if cfg.Terminal == nil || *cfg.Terminal != "alacritty" {
		t.Errorf("terminal = %v, want alacritty", cfg.Terminal)
	}
	if cfg.Threshold != 0.25 {
		t.Errorf("threshold = %v, want 0.25", cfg.Threshold)
	}
	if cfg.EnergyGate != 0.01 {
		t.Errorf("energy gate = %v, want 0.01", cfg.EnergyGate)
	}
	if cfg.Cooldown != 2500*time.Millisecond {
		t.Errorf("cooldown = %v, want 2.5s", cfg.Cooldown)
	}
	if !cfg.DryRun {
		t.Error("dry run should be set")
	}
}

func TestTerminalAutoClearsOverride(t *testing.T) {
	cmd, err := parseArgs([]string{"--terminal", "auto"})
	if err != nil {
		t.Fatalf("config should parse: %v", err)
	}
	if cmd.config.Terminal != nil {
		t.Errorf("terminal = %v, want nil", cmd.config.Terminal)
	}
}

func TestRejectsInvalidValues(t *testing.T) {
	cases := [][]string{
		{"--threshold", "2"},
		{"--energy-gate", "-1"},
		{"--cooldown", "-1"},
		{"--device"},
		{"--terminal"},
		{"--nope"},
	}
	for _, args := range cases {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%v) should fail", args)
		}
	}
}

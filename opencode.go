package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

type StopReport struct {
	Active      int
	Interrupted int
	Errors      []string
}

// StopActiveSessions asks the OpenCode background service to interrupt every
// session that is currently running. This is what the TUI's stop key does, but
// it works even when the terminal window is not focused.
func StopActiveSessions() (StopReport, error) {
	output, err := opencodeAPI("api", "GET", "/api/session/active")
	if err != nil {
		return StopReport{}, err
	}

	sessionIDs, err := parseActiveSessions(output)
	if err != nil {
		return StopReport{}, err
	}

	report := StopReport{Active: len(sessionIDs)}

	for _, sessionID := range sessionIDs {
		path := fmt.Sprintf("/api/session/%s/interrupt", sessionID)
		interrupted, err := opencodeAPI("api", "POST", path)
		if err != nil {
			report.Errors = append(report.Errors, err.Error())
			continue
		}
		if parseInterrupted(interrupted) {
			report.Interrupted++
		}
	}

	return report, nil
}

func opencodeAPI(args ...string) ([]byte, error) {
	command := exec.Command("opencode", args...)
	output, err := command.Output()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			stderr := strings.TrimSpace(string(exitError.Stderr))
			if stderr != "" {
				return nil, fmt.Errorf("opencode %s failed: %s", strings.Join(args, " "), stderr)
			}
			return nil, fmt.Errorf("opencode %s failed", strings.Join(args, " "))
		}
		return nil, fmt.Errorf("could not run opencode: %v", err)
	}

	return output, nil
}

func parseActiveSessions(output []byte) ([]string, error) {
	var response struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return nil, fmt.Errorf("invalid response from opencode: %v", err)
	}
	if response.Data == nil {
		return nil, fmt.Errorf("opencode did not return an active-session map")
	}

	sessions := make([]string, 0, len(response.Data))
	for sessionID := range response.Data {
		sessions = append(sessions, sessionID)
	}
	return sessions, nil
}

func parseInterrupted(output []byte) bool {
	var response struct {
		Interrupted bool `json:"interrupted"`
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return false
	}
	return response.Interrupted
}

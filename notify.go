package main

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// ListeningNotice is a cancellable desktop-notification countdown. The
// notification is updated once per second in a background goroutine so the
// audio loop never blocks.
type ListeningNotice struct {
	cancel   chan struct{}
	stopOnce sync.Once
}

func StartListeningNotice(seconds int) *ListeningNotice {
	notice := &ListeningNotice{cancel: make(chan struct{})}
	go notice.showCountdown(seconds)
	return notice
}

func (n *ListeningNotice) Cancel() {
	n.stopOnce.Do(func() {
		close(n.cancel)
	})
}

func (n *ListeningNotice) showCountdown(seconds int) {
	notificationID := ""

	for remaining := seconds; remaining >= 1; remaining-- {
		select {
		case <-n.cancel:
			return
		default:
		}

		body := fmt.Sprintf(
			"I'm listening... %d\nSay open, open mini, mini, open ChatGPT, open Claude,\ncontinue/resume, stop, help, or never mind. No command cancels.",
			remaining)

		args := []string{
			"--app-name=opencode-voice",
			"--urgency=normal",
			"--expire-time=1500",
			"--print-id",
		}
		if notificationID != "" {
			args = append(args, "--replace-id", notificationID)
		}
		args = append(args, "OpenCode Voice", body)

		output, err := exec.Command("notify-send", args...).Output()
		if err != nil {
			return
		}

		printed := strings.TrimSpace(string(output))
		if printed != "" {
			notificationID = printed
		}

		// Sleep in small steps so a detected command can cancel the countdown
		// without waiting for the full second.
		for i := 0; i < 10; i++ {
			select {
			case <-n.cancel:
				return
			default:
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

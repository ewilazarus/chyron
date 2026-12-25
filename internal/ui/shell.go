package ui

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// runShell runs a topic's command and waits for it. The error is the last thing the command printed, if it failed.
func runShell(id, command string) error {
	c := shell(command)
	c.Env = append(os.Environ(), "CHYRON_TOPIC="+id)
	if home, err := os.UserHomeDir(); err == nil {
		c.Dir = home
	}
	var out tail
	c.Stdout, c.Stderr = &out, &out
	c.WaitDelay = time.Second // something it left running in the background may keep the output open
	err := c.Run()
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return errors.New(last)
	}
	return err
}

// tail keeps the end of what is written to it.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	const keep = 500
	*t = append(*t, p...)
	if len(*t) > keep {
		*t = append(tail{}, (*t)[len(*t)-keep:]...)
	}
	return len(p), nil
}

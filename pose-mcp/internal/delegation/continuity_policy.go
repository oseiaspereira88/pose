package delegation

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// All vendor recognition is explicit policy; the engine has no vendor vocabulary.
type ReviewerLimit struct {
	ExitCodes      []int    `json:"exit_codes,omitempty"`
	OutputPatterns []string `json:"output_patterns,omitempty"`
	ResetPattern   string   `json:"reset_pattern,omitempty"`
}

type ReviewerSession struct {
	Pattern string `json:"pattern"`
}

type ReviewerResume struct {
	Command []string `json:"command"`
	// Commands resumes a task with the access it ran with (spec
	// pose-delegation-task R8); Command is the read access's.
	Commands    map[string][]string `json:"commands,omitempty"`
	MaxResumes  int                 `json:"max_resumes,omitempty"`
	MaxWallTime string              `json:"max_wall_time,omitempty"`
}

func ValidateContinuityAdapter(a ReviewerAdapter) error {
	patterns := []string{}
	if a.Timeout != "" {
		d, e := time.ParseDuration(a.Timeout)
		if e != nil || d <= 0 {
			return fmt.Errorf("timeout must be positive")
		}
	}
	if a.Limit != nil {
		patterns = append(patterns, a.Limit.OutputPatterns...)
		if a.Limit.ResetPattern != "" {
			patterns = append(patterns, a.Limit.ResetPattern)
		}
	}
	if a.Session != nil {
		if a.Session.Pattern == "" {
			return fmt.Errorf("session needs a capture pattern")
		}
		patterns = append(patterns, a.Session.Pattern)
	}
	for _, p := range patterns {
		if len(p) > 4096 {
			return fmt.Errorf("recognition pattern exceeds bound")
		}
		if _, e := regexp.Compile(p); e != nil {
			return e
		}
	}
	for _, p := range []string{SessionPattern(a), ResetPattern(a)} {
		if p != "" && regexp.MustCompile(p).NumSubexp() != 1 {
			return fmt.Errorf("session/reset pattern needs exactly one capture group")
		}
	}
	if a.Resume != nil {
		// A resume declares the read command, the commands per access a task
		// resumes with (spec pose-delegation-task D3), or both.
		commands := [][]string{}
		if len(a.Resume.Command) > 0 {
			commands = append(commands, a.Resume.Command)
		}
		for _, argv := range a.Resume.Commands {
			commands = append(commands, argv)
		}
		if len(commands) == 0 || a.Resume.MaxResumes < 0 || a.Resume.MaxResumes > 100 {
			return fmt.Errorf("resume needs command and bounded nonnegative max_resumes")
		}
		for _, command := range commands {
			hasSession := false
			for i, arg := range command {
				if arg == "{session}" {
					if i == 0 || i > 0 && (command[i-1] == "-c" || command[i-1] == "-e" || command[i-1] == "--eval" || command[i-1] == "--command") {
						return fmt.Errorf("session reference cannot be executable code")
					}
					hasSession = true
				} else if strings.Contains(arg, "{session}") {
					return fmt.Errorf("{session} must be a separate argv element, never interpolated into code")
				}
			}
			if !hasSession {
				return fmt.Errorf("resume command needs {session}")
			}
		}
		if a.Session == nil {
			return fmt.Errorf("resume needs session declaration")
		}
		if a.Resume.MaxWallTime != "" {
			d, e := time.ParseDuration(a.Resume.MaxWallTime)
			if e != nil || d <= 0 {
				return fmt.Errorf("resume max_wall_time must be positive")
			}
		}
	}
	return nil
}

func SessionPattern(a ReviewerAdapter) string {
	if a.Session != nil {
		return a.Session.Pattern
	}
	return ""
}

func ResetPattern(a ReviewerAdapter) string {
	if a.Limit != nil {
		return a.Limit.ResetPattern
	}
	return ""
}

func CaptureReviewValue(pattern, text string) (string, error) {
	if pattern == "" {
		return "", nil
	}
	r, e := regexp.Compile(pattern)
	if e != nil {
		return "", e
	}
	matches := r.FindAllStringSubmatch(text, 3)
	if len(matches) == 0 {
		return "", nil
	}
	if len(matches) != 1 || len(matches[0]) != 2 {
		return "", fmt.Errorf("ambiguous adapter capture")
	}
	value := matches[0][1]
	if len(value) == 0 || len(value) > 2048 || strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("adapter capture is not a bounded reference")
	}
	return value, nil
}

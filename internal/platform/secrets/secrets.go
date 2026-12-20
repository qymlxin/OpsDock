package secrets

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"example.com/opsdock/internal/kernel"
)

// Store resolves secret references (env:VAR or file:/path) without ever returning hardcoded defaults.
type Store struct{}

func NewStore() *Store { return &Store{} }

func (s *Store) Resolve(_ context.Context, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", kernel.NewError(kernel.ErrCodeBadRequest, "empty secret reference")
	}
	if strings.HasPrefix(ref, "env:") {
		name := strings.TrimPrefix(ref, "env:")
		val, ok := os.LookupEnv(name)
		if !ok || val == "" {
			return "", kernel.NewError(kernel.ErrCodeNotFound, fmt.Sprintf("secret env ref %q not set", name))
		}
		return val, nil
	}
	if strings.HasPrefix(ref, "file:") {
		path := strings.TrimPrefix(ref, "file:")
		data, err := os.ReadFile(path)
		if err != nil {
			return "", kernel.WrapError(kernel.ErrCodeNotFound, fmt.Sprintf("secret file ref %q unreadable", path), err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return "", kernel.NewError(kernel.ErrCodeBadRequest, "secret ref must start with env: or file:")
}

var (
	secretKeyPattern   = regexp.MustCompile(`(?i)(password|passwd|secret|token|authorization|api[_-]?key|private[_-]?key|credential|dsn)=([^&\s"']+)`)
	bearerPattern      = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._\-]+`)
	pgDSNPattern       = regexp.MustCompile(`postgres(?:ql)?://[^:@\s]+:([^@\s]+)@`)
	pairingCodePattern = regexp.MustCompile(`(?i)("pairingCode"\s*:\s*")([^"]+)(")`)
)

// Scrub redacts common credential patterns from logs, errors, and audit payloads.
func Scrub(s string) string {
	s = secretKeyPattern.ReplaceAllString(s, "$1=[REDACTED]")
	s = bearerPattern.ReplaceAllString(s, "Bearer [REDACTED]")
	s = pgDSNPattern.ReplaceAllStringFunc(s, func(match string) string {
		idx := strings.Index(match, ":")
		if idx < 0 {
			return match
		}
		second := strings.Index(match[idx+1:], ":")
		if second < 0 {
			return match
		}
		at := strings.LastIndex(match, "@")
		if at < 0 {
			return match
		}
		return match[:idx+1+second+1] + "[REDACTED]" + match[at:]
	})
	s = pairingCodePattern.ReplaceAllString(s, "$1[REDACTED]$3")
	return s
}

// ScrubMap returns a deep-copied map with sensitive keys redacted.
func ScrubMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") ||
			strings.Contains(lower, "token") || strings.Contains(lower, "apikey") ||
			strings.Contains(lower, "api_key") || strings.Contains(lower, "privatekey") ||
			strings.Contains(lower, "pairingcode") || strings.Contains(lower, "authorization") {
			if str, ok := v.(string); ok && (strings.HasPrefix(str, "env:") || strings.HasPrefix(str, "file:")) {
				out[k] = str
			} else {
				out[k] = "[REDACTED]"
			}
			continue
		}
		switch tv := v.(type) {
		case map[string]any:
			out[k] = ScrubMap(tv)
		case string:
			out[k] = Scrub(tv)
		default:
			out[k] = v
		}
	}
	return out
}

package contextops

import (
	"fmt"
	"os"
	"strings"
)

var contextOverrideVars = [...]string{
	"DOCKER_HOST",
	"DOCKER_CONTEXT",
	"DOCKER_TLS_VERIFY",
	"DOCKER_CERT_PATH",
}

// CheckEnvVars rejects context-mutating operations when Docker environment
// variables would override the context selected in config.json (D-37).
// Values are deliberately omitted: DOCKER_CERT_PATH and DOCKER_HOST can expose
// sensitive filesystem or endpoint details in command errors.
func CheckEnvVars() error {
	var set []string
	for _, name := range contextOverrideVars {
		if os.Getenv(name) != "" {
			set = append(set, name)
		}
	}
	if len(set) == 0 {
		return nil
	}
	return fmt.Errorf(
		"environment variables override docker context; context mutation would have no effect\nOffending: %s\nFix: unset %s",
		strings.Join(set, ", "),
		strings.Join(set, " "),
	)
}

// Guard is kept as a concise alias for callers that only need the mutating
// context guard.
func Guard() error {
	return CheckEnvVars()
}

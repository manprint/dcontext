package contextops

import (
	"os"
	"strings"
	"testing"
)

func TestCheckEnvVarsAllowsUnsetEnvironment(t *testing.T) {
	clearContextOverrideVars(t)

	if err := CheckEnvVars(); err != nil {
		t.Fatalf("unset Docker variables must pass: %v", err)
	}
}

func TestCheckEnvVarsBlocksEachVariable(t *testing.T) {
	for _, variable := range contextOverrideVars {
		t.Run(variable, func(t *testing.T) {
			clearContextOverrideVars(t)
			t.Setenv(variable, "set")

			err := CheckEnvVars()
			if err == nil {
				t.Fatal("expected context guard error")
			}
			if !strings.Contains(err.Error(), variable) {
				t.Fatalf("error must name %s: %v", variable, err)
			}
			if !strings.Contains(err.Error(), "unset "+variable) {
				t.Fatalf("error must provide unset hint for %s: %v", variable, err)
			}
			if strings.Contains(err.Error(), "=set") {
				t.Fatalf("error must not leak variable value: %v", err)
			}
		})
	}
}

func clearContextOverrideVars(t *testing.T) {
	t.Helper()
	for _, variable := range contextOverrideVars {
		if value, ok := os.LookupEnv(variable); ok {
			t.Setenv(variable, "")
			_ = value
		}
	}
}

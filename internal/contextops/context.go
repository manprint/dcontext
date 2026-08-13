package contextops

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"github.com/docker/cli/cli/config"
)

// ctxRow is one row of `docker context ls --format json` output. The JSON
// keys are Go-struct field names as emitted by the CLI — Current, Name,
// DockerEndpoint, Description, Error — NOT lowercase keys (verified live,
// Pitfall 7).
type ctxRow struct {
	Name           string
	Current        bool
	Description    string
	DockerEndpoint string
	Error          string
}

// ContextExists reports whether a context with the exact name exists in the
// context store, via `docker context ls --format json` re-exec. Rows are
// stream-decoded; a decode error is fatal (returned), an exact name match
// short-circuits to true.
func ContextExists(ctx context.Context, name string) (bool, error) {
	out, err := reexec(ctx, "context", "ls", "--format", "json")
	if err != nil {
		return false, err
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var row ctxRow
		if err := dec.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			return false, err
		}
		if row.Name == name {
			return true, nil
		}
	}
	return false, nil
}

// CurrentContext returns the currentContext value from the docker config
// file (D-10).
//
// The cli/config loader is DOCKER_CONFIG-aware and returns the typed parsed
// ConfigFile, so no hand-rolled JSON parsing is involved. A "" return means
// the default context is current — NO dcontext environment is active
// (Pitfall 6): the ACTIVE comparison in list is against the concrete
// "dcontext-<name>" strings only, and empty never matches.
func CurrentContext() (string, error) {
	cf, err := config.Load(config.Dir())
	if err != nil {
		return "", err
	}
	return cf.CurrentContext, nil
}

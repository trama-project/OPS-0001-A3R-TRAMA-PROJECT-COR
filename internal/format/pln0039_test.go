package format

import (
	"testing"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/failure"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/formatid"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/urlnorm"
)

func unknownID() formatid.ID {
	return formatid.ID{Family: "casimir", Version: 1}
}

func TestValidatorsAcceptReadableUnknownFamily(t *testing.T) {
	manifest := validManifest()
	manifest.Format = unknownID()
	if err := manifest.Validate(); err != nil {
		t.Errorf("manifest unknown family = %v, want nil", err)
	}
	knowledge := &Knowledge{
		Format: unknownID(), Skills: []string{"*"}, Agents: []string{"claude"},
		Expose: Expose{Documents: []string{}, Tools: []string{}},
	}
	if err := knowledge.Validate(); err != nil {
		t.Errorf("knowledge unknown family = %v, want nil", err)
	}
	pointer := &Pointer{Format: unknownID(), Loom: "https://github.com/x/loom"}
	if err := pointer.Validate(); err != nil {
		t.Errorf("pointer unknown family = %v, want nil", err)
	}
	state := &State{Format: unknownID(), CreatedWith: "test", Agents: map[string]AgentState{}}
	if err := state.Validate(); err != nil {
		t.Errorf("state unknown family = %v, want nil", err)
	}
}

func TestValidatorsTurnUnknownValidationFailureIntoNewer(t *testing.T) {
	manifest := validManifest()
	manifest.Format = unknownID()
	manifest.Name = ""
	err := manifest.ValidateWith(urlnorm.Policy{})
	requireFormatFailure(t, err, failure.CodeFormatNewer, "error.format.family_unknown")
	pointer := &Pointer{Format: unknownID()}
	requireFormatFailure(t, pointer.ValidateWith(urlnorm.Policy{}),
		failure.CodeFormatNewer, "error.format.family_unknown")
	knowledge := &Knowledge{Format: unknownID(), Skills: []string{"../x"}}
	requireFormatFailure(t, knowledge.Validate(), failure.CodeFormatNewer, "error.format.family_unknown")
	state := &State{Format: unknownID()}
	requireFormatFailure(t, state.Validate(), failure.CodeFormatNewer, "error.format.family_unknown")
}

func TestValidatorsStillRejectNewerKnownFamily(t *testing.T) {
	manifest := validManifest()
	manifest.Format = formatid.ID{Family: "cherenkov", Version: 2}
	requireFormatFailure(t, manifest.ValidateWith(urlnorm.Policy{}),
		failure.CodeFormatNewer, "error.format.newer")
}

func requireFormatFailure(t *testing.T, err error, code, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got no error", code)
	}
	ferr, ok := err.(*failure.Error)
	if !ok {
		t.Fatalf("error type = %T, want *failure.Error", err)
	}
	if ferr.Code != code || ferr.Key != key {
		t.Errorf("error = %s/%s, want %s/%s", ferr.Code, ferr.Key, code, key)
	}
}

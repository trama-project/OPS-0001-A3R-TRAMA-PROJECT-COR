// Package formatid defines the format identifier as family plus version and
// the registry of known format families.
package formatid

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// ID is one format: a family and a version. The empty family is the historic
// numeric format. The zero value means "no format".
type ID struct {
	Family  string
	Version int
}

// Legacy returns a format of the historic numeric family.
func Legacy(version int) ID {
	return ID{Version: version}
}

// Cherenkov is the current named family, registered with the numeric family as
// its predecessor.
func init() {
	if err := RegisterFamily("cherenkov", ""); err != nil {
		panic(err)
	}
}

// IsZero reports whether the ID means "no format".
func (id ID) IsZero() bool {
	return id.Family == "" && id.Version <= 0
}

// String renders a format for the user: "-1", "-2" for the numeric family and
// "cherenkov-1" for a named one. The zero value renders as an empty string.
func (id ID) String() string {
	if id.IsZero() {
		return ""
	}
	if id.Family == "" {
		return "-" + strconv.Itoa(id.Version)
	}
	return id.Family + "-" + strconv.Itoa(id.Version)
}

// InvalidError reports a JSON value that is not a valid format.
type InvalidError struct {
	Value string
}

func (e *InvalidError) Error() string {
	return "invalid format value: " + e.Value
}

// UnmarshalJSON reads a numeric format or a named "<family>-<version>" text.
// A number <= 0 or null yields the zero value. Any other shape is invalid,
// including "1" and "-1" written as text.
func (id *ID) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if text == "null" {
		*id = ID{}
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return &InvalidError{Value: text}
		}
		family, version, ok := parseNamed(value)
		if !ok {
			return &InvalidError{Value: value}
		}
		*id = ID{Family: family, Version: version}
		return nil
	}

	var number int
	if err := json.Unmarshal(data, &number); err != nil {
		return &InvalidError{Value: text}
	}
	if number <= 0 {
		*id = ID{}
		return nil
	}
	*id = ID{Version: number}
	return nil
}

// MarshalJSON writes the historic numeric format as a number and a named one as
// "<family>-<version>" text.
func (id ID) MarshalJSON() ([]byte, error) {
	if id.Family == "" {
		return json.Marshal(id.Version)
	}
	if !familyPattern.MatchString(id.Family) || id.Version < 1 {
		return nil, fmt.Errorf("formatid: invalid format %q", id.String())
	}
	return json.Marshal(id.String())
}

var familyPattern = regexp.MustCompile(`^[a-z]+$`)

var namedPattern = regexp.MustCompile(`^([a-z]+)-([1-9][0-9]*)$`)

func parseNamed(value string) (string, int, bool) {
	match := namedPattern.FindStringSubmatch(value)
	if match == nil {
		return "", 0, false
	}
	version, err := strconv.Atoi(match[2])
	if err != nil || version < 1 {
		return "", 0, false
	}
	return match[1], version, true
}

// Family registry. The historic numeric family "" is always known and is the
// root of the chain; each known family declares its immediate predecessor.
var (
	familiesMu sync.RWMutex
	families   = map[string]string{"": ""}
)

// RegisterFamily declares a known family and its immediate predecessor. The
// chain is linear: a family can only have one successor and its predecessor
// must already be known.
func RegisterFamily(name, predecessor string) error {
	if !familyPattern.MatchString(name) {
		return fmt.Errorf("formatid: invalid family %q", name)
	}
	familiesMu.Lock()
	defer familiesMu.Unlock()
	if _, exists := families[name]; exists {
		return fmt.Errorf("formatid: family %q already registered", name)
	}
	if _, ok := families[predecessor]; !ok {
		return fmt.Errorf("formatid: unknown predecessor family %q", predecessor)
	}
	for existing, pred := range families {
		if existing != "" && pred == predecessor {
			return fmt.Errorf("formatid: family %q already has successor %q", predecessor, existing)
		}
	}
	families[name] = predecessor
	return nil
}

// UnregisterFamily removes a family with no successor. It is meant for tests
// that inject fictitious families; production never calls it.
func UnregisterFamily(name string) {
	if name == "" {
		return
	}
	familiesMu.Lock()
	defer familiesMu.Unlock()
	for existing, pred := range families {
		if pred == name && existing != name {
			return
		}
	}
	delete(families, name)
}

// KnownFamily reports whether family is registered. The historic empty family
// is always known.
func KnownFamily(family string) bool {
	familiesMu.RLock()
	defer familiesMu.RUnlock()
	_, ok := families[family]
	return ok
}

// Predecessor returns the immediate predecessor family and whether family is
// known. The historic family has no predecessor.
func Predecessor(family string) (string, bool) {
	familiesMu.RLock()
	defer familiesMu.RUnlock()
	pred, ok := families[family]
	if !ok || family == "" {
		return "", false
	}
	return pred, true
}

// FamilyRank returns the position of family in the chain, root first.
func FamilyRank(family string) (int, bool) {
	familiesMu.RLock()
	defer familiesMu.RUnlock()
	if _, ok := families[family]; !ok {
		return 0, false
	}
	rank := 0
	for current := family; current != ""; {
		pred, ok := families[current]
		if !ok {
			return 0, false
		}
		rank++
		current = pred
	}
	return rank, true
}

// Compare orders two formats: within a family by version and between families
// by the predecessor chain. Unknown families compare as greater than known
// ones and among themselves by name, though callers check KnownFamily first.
func Compare(a, b ID) int {
	if a.Family == b.Family {
		switch {
		case a.Version < b.Version:
			return -1
		case a.Version > b.Version:
			return 1
		default:
			return 0
		}
	}
	ra, oka := FamilyRank(a.Family)
	rb, okb := FamilyRank(b.Family)
	switch {
	case oka && okb:
		if ra < rb {
			return -1
		}
		if ra > rb {
			return 1
		}
		return 0
	case oka && !okb:
		return -1
	case !oka && okb:
		return 1
	}
	if a.Family < b.Family {
		return -1
	}
	if a.Family > b.Family {
		return 1
	}
	return 0
}

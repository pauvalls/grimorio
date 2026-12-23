package rules5e

import (
	"fmt"
	"strings"
	"sync"
)

var (
	customMu      sync.RWMutex
	customClasses = map[string]*ClassInfo{}
)

func classKey(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	return strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u",
	).Replace(s)
}

// RegisterCustomClass adds or replaces a homebrew/generated class in the
// runtime rules registry so character creation and level-up can use it.
func RegisterCustomClass(ci *ClassInfo) error {
	if ci == nil {
		return fmt.Errorf("class info is required")
	}
	name := classKey(ci.Name)
	if name == "" {
		return fmt.Errorf("class name is required")
	}
	if ci.HitDie < 6 || ci.HitDie > 12 {
		return fmt.Errorf("hit die must be between 6 and 12")
	}
	switch ci.Caster {
	case CasterNone, CasterFull, CasterHalf, CasterArtificer, CasterPact:
	default:
		return fmt.Errorf("invalid caster type %q", ci.Caster)
	}
	cp := *ci
	cp.Name = name
	if len(cp.Saves) == 0 {
		cp.Saves = []string{"str", "con"}
	}
	if cp.Features == nil {
		cp.Features = map[int][]FeatureDef{}
	}
	customMu.Lock()
	defer customMu.Unlock()
	customClasses[name] = &cp
	return nil
}

// UnregisterCustomClass removes a homebrew class from the runtime registry.
func UnregisterCustomClass(input string) {
	customMu.Lock()
	defer customMu.Unlock()
	delete(customClasses, classKey(input))
}

func lookupCustom(input string) (*ClassInfo, bool) {
	key := classKey(input)
	customMu.RLock()
	defer customMu.RUnlock()
	if c, ok := customClasses[key]; ok {
		return c, true
	}
	for _, c := range customClasses {
		for _, alias := range c.Aliases {
			if classKey(alias) == key {
				return c, true
			}
		}
	}
	return nil, false
}

// IsCustomClass reports whether input matches a registered homebrew class.
func IsCustomClass(input string) bool {
	_, ok := lookupCustom(input)
	return ok
}

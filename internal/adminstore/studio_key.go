package adminstore

import "strings"

// StudioTokenForOwner resolves an active, console-minted key by its name and
// its authenticated owner. The hash remains server-side for budget identity;
// it must never be serialized. Admin status alone does not grant ownership.
func (s *Store) StudioTokenForOwner(owner, name string) (Token, bool) {
	owner = strings.TrimSpace(owner)
	name = strings.TrimSpace(name)
	if owner == "" || name == "" {
		return Token{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.st.Tokens {
		if !t.Disabled && t.Hash != "" && strings.EqualFold(t.Owner, owner) && strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return Token{}, false
}

package authn

import "slices"

// The scope catalog. NOTE: these strings are a wire contract with every minted key.
const (
	ScopePostsRead    = "posts:read"
	ScopePostsWrite   = "posts:write"
	ScopePostsAdmin   = "posts:admin"
	ScopeAPIKeysRead  = "apikeys:read"
	ScopeAPIKeysWrite = "apikeys:write"
	ScopeMembersRead  = "members:read"

	ScopeProjectsRead  = "projects:read"
	ScopeDevicesRead   = "devices:read"
	ScopeDevicesWrite  = "devices:write"
	ScopeMessagesRead  = "messages:read"
	ScopeMessagesWrite = "messages:write"
	ScopeChatsRead     = "chats:read"
	ScopeChatsWrite    = "chats:write"
	ScopeContactsRead  = "contacts:read"

	ScopeWebhooksRead  = "webhooks:read"
	ScopeWebhooksWrite = "webhooks:write"
)

// ScopeLevel names where a scope's authority lives: inside one project, or across the org itself.
type ScopeLevel string

// The scope levels. An org-level scope acts on the org (its projects, its members), never on one project's data.
const (
	LevelProject ScopeLevel = "project"
	LevelOrg     ScopeLevel = "org"
)

type scopeSpec struct {
	name    string
	level   ScopeLevel
	retired bool
	demo    bool
	// SECURITY: true only when every route the scope opens confines a device-bound key to its devices' rows.
	deviceBindable bool
}

// NOTE: apikeys:write is retired because only a person may manage keys; keys holding it keep validating.
// NOTE: the posts scopes belong to the demo blog module: valid and mintable for API keys, never offered in the console or to OAuth tokens.
var catalog = []scopeSpec{ //nolint:gochecknoglobals // immutable catalog, read only through the functions below.
	{name: ScopePostsRead, level: LevelProject, demo: true},
	{name: ScopePostsWrite, level: LevelProject, demo: true},
	{name: ScopePostsAdmin, level: LevelProject, demo: true},
	{name: ScopeAPIKeysRead, level: LevelProject},
	{name: ScopeAPIKeysWrite, level: LevelProject, retired: true},
	{name: ScopeMembersRead, level: LevelOrg},
	{name: ScopeProjectsRead, level: LevelProject},
	{name: ScopeDevicesRead, level: LevelProject, deviceBindable: true},
	{name: ScopeDevicesWrite, level: LevelProject, deviceBindable: true},
	{name: ScopeMessagesRead, level: LevelProject, deviceBindable: true},
	{name: ScopeMessagesWrite, level: LevelProject, deviceBindable: true},
	{name: ScopeChatsRead, level: LevelProject, deviceBindable: true},
	{name: ScopeChatsWrite, level: LevelProject, deviceBindable: true},
	{name: ScopeContactsRead, level: LevelProject, deviceBindable: true},
	{name: ScopeWebhooksRead, level: LevelProject},
	{name: ScopeWebhooksWrite, level: LevelProject},
}

// AllScopes returns every scope in the catalog, retired ones included.
func AllScopes() []string {
	out := make([]string, 0, len(catalog))
	for _, s := range catalog {
		out = append(out, s.name)
	}
	return out
}

// MintableScopes returns the scopes a new key may be granted, in catalog order.
func MintableScopes() []string {
	out := make([]string, 0, len(catalog))
	for _, s := range catalog {
		if !s.retired {
			out = append(out, s.name)
		}
	}
	return out
}

// ConsoleScopes returns the scopes the console API-key form offers: mintable, minus the demo scopes.
func ConsoleScopes() []string { return productScopes() }

// TokenScopes returns the scopes an OAuth token may hold, in catalog order: mintable, minus the demo scopes, which stay API-key only.
func TokenScopes() []string { return productScopes() }

// TokenScope reports whether an OAuth token may hold scope.
func TokenScope(scope string) bool { return slices.Contains(TokenScopes(), scope) }

func productScopes() []string {
	out := make([]string, 0, len(catalog))
	for _, s := range catalog {
		if !s.retired && !s.demo {
			out = append(out, s.name)
		}
	}
	return out
}

// Valid reports whether scope is in the catalog.
func Valid(scope string) bool {
	return slices.ContainsFunc(catalog, func(s scopeSpec) bool { return s.name == scope })
}

// DeviceBindable reports whether a key bound to devices may hold scope.
func DeviceBindable(scope string) bool {
	return slices.ContainsFunc(catalog, func(s scopeSpec) bool { return s.name == scope && s.deviceBindable })
}

// Mintable reports whether a new key may be granted scope.
func Mintable(scope string) bool { return slices.Contains(MintableScopes(), scope) }

// LevelOf returns scope's level, or false for a scope outside the catalog.
func LevelOf(scope string) (ScopeLevel, bool) {
	i := slices.IndexFunc(catalog, func(s scopeSpec) bool { return s.name == scope })
	if i < 0 {
		return "", false
	}
	return catalog[i].level, true
}

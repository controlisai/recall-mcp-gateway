// Package attributes implements the attribute registry and resolution for
// governance evaluation (Phase 3B).
//
// Attributes come from 4 sources with priority ordering:
//
//	1. Platform-Computed (highest) — gateway-computed, cannot be overridden
//	   e.g. agent:complianceBand, velocity:*:count, schedule:*:active
//
//	2. Tool-Registry — auto-detected from tool metadata
//	   e.g. intent:riskClassification, intent:blastRadius
//
//	3. Agent-Registry — from agent config
//	   e.g. agent:trustLevel, agent:scope, agent:environment
//
//	4. Client-Provided (lowest) — via _meta in MCP or headers
//	   Must be pre-registered (no freeform). e.g. custom attributes
//
// The registry tracks registered attribute definitions. The resolver merges
// attributes from all sources at evaluation time, respecting priority.
package attributes

// Source identifies where an attribute value comes from.
type Source int

const (
	SourcePlatformComputed Source = iota // highest priority
	SourceToolRegistry
	SourceAgentRegistry
	SourceClientProvided // lowest priority
)

// Definition describes a registered attribute.
type Definition struct {
	Name        string `json:"name"`        // e.g. "agent:trustLevel", "intent:riskClassification"
	Source      Source `json:"source"`
	ValueType   string `json:"valueType"`   // "string", "number", "boolean", "enum"
	EnumValues  []string `json:"enumValues,omitempty"` // valid values for enum type
	Description string `json:"description,omitempty"`
}

// Registry holds all registered attribute definitions.
// Phase 3B populates this from tool profiles, agent configs, and admin API.
type Registry struct {
	definitions map[string]Definition
}

// NewRegistry creates an empty attribute registry.
func NewRegistry() *Registry {
	return &Registry{definitions: make(map[string]Definition)}
}

// Register adds or updates an attribute definition.
func (r *Registry) Register(def Definition) {
	r.definitions[def.Name] = def
}

// Get returns a definition by name, or nil if not registered.
func (r *Registry) Get(name string) *Definition {
	d, ok := r.definitions[name]
	if !ok {
		return nil
	}
	return &d
}

// All returns all registered definitions.
func (r *Registry) All() []Definition {
	result := make([]Definition, 0, len(r.definitions))
	for _, d := range r.definitions {
		result = append(result, d)
	}
	return result
}

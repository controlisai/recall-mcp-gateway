package detect

import (
	"strings"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
)

// Profiler classifies tools by analyzing their name, description, and input schema.
type Profiler struct {
	mu        sync.RWMutex
	profiles  map[string]*ToolProfile
	overrides map[string]ToolAttributeOverride // persisted overrides, keyed by tool name
}

// NewProfiler creates a new tool profiler.
func NewProfiler() *Profiler {
	return &Profiler{
		profiles:  make(map[string]*ToolProfile),
		overrides: make(map[string]ToolAttributeOverride),
	}
}

// ProfileTools analyzes all tools and stores their profiles.
// Any previously registered overrides are re-applied after classification.
func (p *Profiler) ProfileTools(serverName string, tools []mcp.Tool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range tools {
		profile := classifyTool(serverName, t)
		p.profiles[t.Name] = profile
		// Re-apply any persisted override for this tool
		if o, ok := p.overrides[t.Name]; ok {
			applyOverrideToProfile(profile, o)
		}
	}
}

// GetProfile returns the profile for a tool, or nil if not profiled.
func (p *Profiler) GetProfile(toolName string) *ToolProfile {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.profiles[toolName]
}

// OverrideRiskLevel sets a manual risk level for a tool.
func (p *Profiler) OverrideRiskLevel(toolName, riskLevel string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	profile := p.profiles[toolName]
	if profile == nil {
		return false
	}
	profile.RiskLevel = riskLevel
	return true
}

// ToolAttributeOverride holds user-specified attribute values (empty = no override).
type ToolAttributeOverride struct {
	RiskTier             string
	BlastRadius          string
	Reversible           string // "true", "false", or "" (no override)
	DataSensitivity      string
	AuthorityRequirement string
}

// ApplyOverride applies user overrides to a tool's governance attributes.
// The override is stored so it survives re-profiling (server reconnect).
func (p *Profiler) ApplyOverride(toolName string, o ToolAttributeOverride) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Always store the override for re-application after ProfileTools
	p.overrides[toolName] = o
	// Apply immediately if profile exists
	if profile := p.profiles[toolName]; profile != nil {
		applyOverrideToProfile(profile, o)
	}
}

// applyOverrideToProfile mutates a profile with override values. Caller must hold the lock.
func applyOverrideToProfile(profile *ToolProfile, o ToolAttributeOverride) {
	if o.RiskTier != "" {
		profile.RiskTier = o.RiskTier
	}
	if o.BlastRadius != "" {
		profile.BlastRadius = o.BlastRadius
	}
	if o.Reversible == "true" {
		profile.Reversible = true
	} else if o.Reversible == "false" {
		profile.Reversible = false
	}
	if o.DataSensitivity != "" {
		profile.DataSensitivity = o.DataSensitivity
	}
	if o.AuthorityRequirement != "" {
		profile.AuthorityRequirement = o.AuthorityRequirement
	}
}

// AllProfiles returns all tool profiles.
func (p *Profiler) AllProfiles() []*ToolProfile {
	p.mu.RLock()
	defer p.mu.RUnlock()
	result := make([]*ToolProfile, 0, len(p.profiles))
	for _, profile := range p.profiles {
		result = append(result, profile)
	}
	return result
}

// ProfilesByRisk returns profiles grouped by risk level.
func (p *Profiler) ProfilesByRisk() map[string][]*ToolProfile {
	p.mu.RLock()
	defer p.mu.RUnlock()
	result := map[string][]*ToolProfile{
		"CRITICAL": {},
		"HIGH":     {},
		"MEDIUM":   {},
		"LOW":      {},
	}
	for _, profile := range p.profiles {
		result[profile.RiskLevel] = append(result[profile.RiskLevel], profile)
	}
	return result
}

func classifyTool(serverName string, tool mcp.Tool) *ToolProfile {
	profile := &ToolProfile{
		Name:   tool.Name,
		Server: serverName,
	}

	text := strings.ToLower(tool.Name + " " + tool.Description)

	// Find the highest-priority category that matches
	bestCat := ""
	bestPriority := -1

	for _, cat := range CategoryPriority {
		keywords := CategoryKeywords[cat]
		for _, kw := range keywords {
			if strings.Contains(text, kw) {
				priority := categoryIndex(cat)
				if priority > bestPriority {
					bestCat = cat
					bestPriority = priority
					profile.RiskReasons = append(profile.RiskReasons, "keyword: "+kw)
				}
				break // one match per category is enough
			}
		}
	}

	if bestCat == "" {
		bestCat = "READ_ONLY" // default to safest
		profile.RiskReasons = append(profile.RiskReasons, "no risk keywords detected")
	}
	profile.Category = bestCat
	profile.RiskLevel = RiskByCategory[bestCat]

	// Analyze input schema for unbounded inputs
	profile.InputRisk = analyzeInputRisk(tool)
	if profile.InputRisk == "UNBOUNDED" {
		profile.RiskReasons = append(profile.RiskReasons, "accepts freeform string input")
		profile.RiskLevel = elevateRisk(profile.RiskLevel)
	}

	// Governance dimensions — 5 independent heuristics, operation-aware
	classifyGovernanceDimensions(profile, text, tool.InputSchema.Properties)

	return profile
}

// classifyGovernanceDimensions runs independent heuristics for each governance dimension.
func classifyGovernanceDimensions(p *ToolProfile, toolText string, properties map[string]any) {
	p.RiskTier = classifyRiskTier(toolText)
	p.BlastRadius = classifyBlastRadius(toolText, properties, p.Category)
	p.Reversible = classifyReversibility(toolText)
	p.DataSensitivity = classifyDataSensitivity(toolText, properties)
	p.AuthorityRequirement = classifyAuthorityRequirement(p)
}

// classifyAuthorityRequirement derives authority requirement from other dimensions.
func classifyAuthorityRequirement(p *ToolProfile) string {
	if p.RiskTier == "DESTRUCTIVE" || p.BlastRadius == "CRITICAL" {
		return "ALWAYS"
	}
	if p.RiskTier == "SENSITIVE" || p.BlastRadius == "HIGH" || p.DataSensitivity == "PHI" {
		return "CONDITIONAL"
	}
	return "NONE"
}

func classifyRiskTier(text string) string {
	destructiveVerbs := []string{"delete", "drop", "terminate", "kill", "destroy", "purge", "truncate", "wipe", "erase"}
	for _, v := range destructiveVerbs {
		if strings.Contains(text, v) {
			return "DESTRUCTIVE"
		}
	}
	sensitiveVerbs := []string{"write", "update", "create", "modify", "execute", "send", "transfer", "deploy", "insert", "move", "rename", "configure"}
	for _, v := range sensitiveVerbs {
		if strings.Contains(text, v) {
			return "SENSITIVE"
		}
	}
	return "LOW"
}

func classifyBlastRadius(text string, schema map[string]any, category string) string {
	raw := classifyRawBlastRadius(text, schema)

	// Cap blast radius based on operation category:
	// Read-only operations cannot cause damage regardless of scope.
	// Data transfers are reversible, cap at HIGH.
	switch category {
	case "READ_ONLY":
		if raw == "CRITICAL" || raw == "HIGH" {
			return "MEDIUM"
		}
	case "DATA_TRANSFER":
		if raw == "CRITICAL" {
			return "HIGH"
		}
	}
	return raw
}

func classifyRawBlastRadius(text string, schema map[string]any) string {
	criticalScope := []string{"all ", "every ", "entire ", "system-wide", "global", "database", "cluster", "recursive"}
	for _, s := range criticalScope {
		if strings.Contains(text, s) {
			return "CRITICAL"
		}
	}
	highScope := []string{"bulk", "batch", "table", "collection", "namespace", "schema", "multiple"}
	for _, s := range highScope {
		if strings.Contains(text, s) {
			return "HIGH"
		}
	}
	if hasUnboundedArrayInput(schema) {
		return "MEDIUM"
	}
	singleScope := []string{"by_id", "single", "one ", "specific"}
	for _, s := range singleScope {
		if strings.Contains(text, s) {
			return "LOW"
		}
	}
	return "LOW"
}

func classifyReversibility(text string) bool {
	recoverablePatterns := []string{"soft_delete", "soft delete", "trash", "archive", "recycle"}
	for _, p := range recoverablePatterns {
		if strings.Contains(text, p) {
			return true
		}
	}
	irreversiblePatterns := []string{"delete", "drop", "truncate", "purge", "destroy", "remove permanently", "force", "wipe", "erase"}
	for _, p := range irreversiblePatterns {
		if strings.Contains(text, p) {
			return false
		}
	}
	return true
}

func classifyDataSensitivity(text string, schema map[string]any) string {
	phiPatterns := []string{"patient", "diagnosis", "medical", "health_record", "treatment", "prescription", "clinical", "hipaa", "health record", "medical record"}
	for _, p := range phiPatterns {
		if strings.Contains(text, p) {
			return "PHI"
		}
	}
	if schemaFieldsMatch(schema, phiPatterns) {
		return "PHI"
	}
	piiPatterns := []string{"email", "phone", "ssn", "social_security", "credit_card", "address", "passport", "license_number", "date_of_birth", "personal"}
	for _, p := range piiPatterns {
		if strings.Contains(text, p) {
			return "PII"
		}
	}
	if schemaFieldsMatch(schema, piiPatterns) {
		return "PII"
	}
	return "MINIMAL"
}

// hasUnboundedArrayInput checks if schema has array properties without maxItems.
func hasUnboundedArrayInput(schema map[string]any) bool {
	for _, prop := range schema {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		if propMap["type"] == "array" {
			if _, hasMax := propMap["maxItems"]; !hasMax {
				return true
			}
		}
	}
	return false
}

// schemaFieldsMatch checks if any property name in the schema matches any pattern.
func schemaFieldsMatch(schema map[string]any, patterns []string) bool {
	for fieldName := range schema {
		lower := strings.ToLower(fieldName)
		for _, p := range patterns {
			if strings.Contains(lower, p) {
				return true
			}
		}
	}
	return false
}

func analyzeInputRisk(tool mcp.Tool) string {
	for _, prop := range tool.InputSchema.Properties {
		propMap, ok := prop.(map[string]any)
		if !ok {
			continue
		}
		propType, _ := propMap["type"].(string)
		if propType == "string" {
			if _, hasEnum := propMap["enum"]; hasEnum {
				continue
			}
			if _, hasPattern := propMap["pattern"]; hasPattern {
				continue
			}
			return "UNBOUNDED"
		}
		if propType == "array" {
			return "UNBOUNDED"
		}
	}
	return "BOUNDED"
}

func categoryIndex(cat string) int {
	for i, c := range CategoryPriority {
		if c == cat {
			return i
		}
	}
	return -1
}

func elevateRisk(level string) string {
	switch level {
	case "LOW":
		return "MEDIUM"
	case "MEDIUM":
		return "HIGH"
	case "HIGH":
		return "CRITICAL"
	default:
		return level
	}
}

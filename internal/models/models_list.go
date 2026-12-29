package models

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

// PricingModelSource returns pricing entries for model discovery.
type PricingModelSource func() []ModelPricing

// ModelsListDeps holds dependencies for the GET /v1/models handler.
type ModelsListDeps struct {
	Registry       *Registry
	AgentResolver  AgentResolver
	AgentLookup    AgentLookup
	PricingModels  PricingModelSource // optional: models from pricing table
}

// openAIModel is the OpenAI-compatible model object.
type openAIModel struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// openAIModelList is the OpenAI-compatible list response.
type openAIModelList struct {
	Object string        `json:"object"`
	Data   []openAIModel `json:"data"`
}

// ModelsListHandler returns an http.Handler for GET /v1/models.
// Returns available models filtered by the calling agent's AllowedModels.
func ModelsListHandler(deps ModelsListDeps) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":{"message":"method not allowed","type":"invalid_request_error"}}`, http.StatusMethodNotAllowed)
			return
		}

		// Resolve agent identity
		agentID, _ := deps.AgentResolver(r)

		// Get all available models from registry (aliases + provider allowed_models)
		allModels := deps.Registry.ListModels()

		// Source 3: Models from pricing table — only for provider types where
		// NO provider of that type has explicit allowed_models configured.
		// If a provider has allowed_models, its entries are authoritative.
		if deps.PricingModels != nil {
			seen := make(map[string]bool, len(allModels))
			for _, m := range allModels {
				seen[m.ID] = true
			}
			providers := deps.Registry.Providers()
			enabledTypes := make(map[ProviderType]string)    // type → first enabled provider name
			typesWithAllowedModels := make(map[ProviderType]bool) // types that have explicit allowed_models
			for _, p := range providers {
				if p.Enabled {
					if _, ok := enabledTypes[p.Type]; !ok {
						enabledTypes[p.Type] = p.Name
					}
					if len(p.AllowedModels) > 0 {
						typesWithAllowedModels[p.Type] = true
					}
				}
			}
			for _, pm := range deps.PricingModels() {
				if seen[pm.Model] {
					continue
				}
				pt := ProviderType(pm.ProviderType)
				// Skip pricing entries for provider types that have explicit allowed_models
				if typesWithAllowedModels[pt] {
					continue
				}
				if ownerName, ok := enabledTypes[pt]; ok {
					seen[pm.Model] = true
					allModels = append(allModels, ModelInfo{ID: pm.Model, OwnedBy: ownerName})
				}
			}
		}

		// Filter by agent's allowed models
		var agent *config.AgentConfig
		if deps.AgentLookup != nil {
			agent = deps.AgentLookup(agentID)
		}

		data := make([]openAIModel, 0, len(allModels))
		for _, m := range allModels {
			// Filter by agent's (provider, model) access. OwnedBy is provider name for
			// provider models, or "aliases" for alias entries. Use "*" for aliases since
			// they resolve to a specific provider at call time.
			if agent != nil {
				providerForAccess := m.OwnedBy
				if providerForAccess == "aliases" {
					providerForAccess = "*"
				}
				if !agent.HasModelAccess(providerForAccess, m.ID) {
					continue
				}
			}
			data = append(data, openAIModel{
				ID:      m.ID,
				Object:  "model",
				Created: 0,
				OwnedBy: m.OwnedBy,
			})
		}

		w.Header().Set("Content-Type", "application/json")

		// Detect Anthropic-format client (Claude Code with ANTHROPIC_BASE_URL)
		// Claude Code sends anthropic-version header, x-api-key, or non-rp_ Bearer token.
		// Note: rp_ gateway tokens (rp_...) in x-api-key are promoted to X-Recall-Key
		// by AuthenticateWithClaims, so x-api-key may be empty after agent resolution.
		// Anthropic-Version is the reliable signal — Claude Code always sends it.
		isAnthropic := r.Header.Get("Anthropic-Version") != "" || r.Header.Get("X-Api-Key") != ""
		if !isAnthropic {
			if auth := r.Header.Get("Authorization"); auth != "" && !strings.HasPrefix(auth, "Bearer rp_") {
				isAnthropic = true // subscription passthrough — not a gateway token
			}
		}
		if isAnthropic {
			// Return Anthropic-format model list for Claude Code /model picker
			type anthropicModel struct {
				Type        string `json:"type"`
				ID          string `json:"id"`
				DisplayName string `json:"display_name,omitempty"`
				CreatedAt   string `json:"created_at,omitempty"`
			}
			anthropicData := make([]anthropicModel, 0, len(data))
			for _, m := range data {
				anthropicData = append(anthropicData, anthropicModel{
					Type:        "model",
					ID:          m.ID,
					DisplayName: m.ID,
				})
			}
			json.NewEncoder(w).Encode(map[string]any{
				"data":     anthropicData,
				"has_more": false,
			})
			return
		}

		// Default: OpenAI format
		json.NewEncoder(w).Encode(openAIModelList{
			Object: "list",
			Data:   data,
		})
	})
}

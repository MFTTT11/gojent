package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ijaidev/gojent/core/llm"
)

// checkRequestFeatures rejects requests the model cannot honor instead of
// letting an adapter silently degrade them.
func checkRequestFeatures(modelID string, features llm.Features, request *llm.Request) error {
	var missing []string
	add := func(feature string) {
		if !slices.Contains(missing, feature) {
			missing = append(missing, feature)
		}
	}

	if len(request.Tools) > 0 && !features.Tools {
		add("tools")
	}
	if request.State.EffectiveMode() == llm.StateModeServer && !features.ServerState {
		add("server state")
	}
	if reasoningRequested(request.Reasoning) && !features.Reasoning {
		add("reasoning")
	}
	if request.PromptCache != nil {
		if err := request.PromptCache.Validate(); err != nil {
			return err
		}
		if request.PromptCache.Active() {
			if features.PromptCaching != llm.CacheModeAutomatic && features.PromptCaching != llm.CacheModeExplicit {
				add("prompt caching")
			}
			if request.PromptCache.TTL != "" && !features.PromptCacheTTL {
				add("prompt cache ttl")
			}
			if request.PromptCache.Key != "" && !features.PromptCacheKey {
				add("prompt cache key")
			}
		}
	}
	if request.ResponseFormat != nil && !features.StrictJSONSchema {
		switch request.ResponseFormat.Type {
		case llm.ResponseFormatJSONSchema:
			add("json schema")
		case llm.ResponseFormatJSON:
			add("json output")
		}
		if request.ResponseFormat.Strict {
			add("strict json schema")
		}
	}

	for _, definition := range request.Tools {
		switch definition.EffectiveKind() {
		case llm.ToolKindServer:
			if !features.HostedTools {
				add("hosted tools")
			}
		case llm.ToolKindMCP:
			if !features.MCP {
				add("mcp")
			}
		}
	}

	for _, message := range request.Messages {
		for _, part := range message.Content {
			switch p := part.(type) {
			case *llm.FilePart:
				checkFilePart(p, features, add)
			case *llm.ToolResultPart:
				for _, nested := range p.Content {
					if filePart, ok := nested.(*llm.FilePart); ok {
						checkFilePart(filePart, features, add)
					}
				}
			case *llm.ToolCallPart:
				switch p.EffectiveKind() {
				case llm.ToolKindServer:
					if !features.HostedTools {
						add("hosted tools")
					}
				case llm.ToolKindMCP:
					if !features.MCP {
						add("mcp")
					}
				}
			}
		}
	}

	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return fmt.Errorf("%w: model %q does not support %s", llm.ErrUnsupported, modelID, strings.Join(missing, ", "))
}

func reasoningRequested(cfg *llm.ReasoningConfig) bool {
	if cfg == nil {
		return false
	}
	if cfg.Level != "" && cfg.Level != llm.ReasoningLevelNone {
		return true
	}
	if cfg.BudgetTokens != nil && *cfg.BudgetTokens > 0 {
		return true
	}
	return cfg.IncludeThoughts != nil && *cfg.IncludeThoughts
}

func checkFilePart(p *llm.FilePart, features llm.Features, add func(string)) {
	if p == nil {
		return
	}
	mimeType := strings.ToLower(p.MIMEType)
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		if !features.Vision {
			add("vision")
		}
	case strings.HasPrefix(mimeType, "audio/"):
		if !features.AudioIn {
			add("audio input")
		}
	case strings.HasPrefix(mimeType, "video/"):
		if !features.Video {
			add("video")
		}
	default:
		if !features.Documents {
			add("documents")
		}
	}
}

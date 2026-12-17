package theme

import "image/color"

// ProviderColor returns the distinct visual identity color for each coding agent.
func ProviderColor(providerID string) color.Color {
	switch providerID {
	case "codex":
		return Green // ChatGPT / Codex — Emerald
	case "gemini":
		return Cyan // Google Gemini — Blue/Cyan
	default:
		return Amber // Claude Code — Amber/Orange
	}
}

// ProviderShortBadge returns a compact label shown in sidebar rows and headers.
func ProviderShortBadge(providerID string) string {
	switch providerID {
	case "codex":
		return "GPT"
	case "gemini":
		return "GEM"
	default:
		return "CLD"
	}
}

// ProviderDisplayName returns the friendly display name for a provider ID.
func ProviderDisplayName(providerID string) string {
	switch providerID {
	case "codex":
		return "ChatGPT (Codex)"
	case "gemini":
		return "Google Gemini"
	default:
		return "Claude Code"
	}
}

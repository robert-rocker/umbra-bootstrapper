package domain

import (
	"slices"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

const workPolicyReason = "blocked by work profile policy (ADR 0007 / ADR 0050)"

// PolicyDecision records whether an item is permitted under a ModeManifest.
type PolicyDecision struct {
	Allowed bool
	Reason  string
}

// EvaluateComponent checks whether a component is allowed under the profile.
func EvaluateComponent(profile ModeManifest, component string) PolicyDecision {
	if slices.Contains(profile.BlockedComponents, component) {
		return PolicyDecision{Allowed: false, Reason: workPolicyReason}
	}
	return PolicyDecision{Allowed: true}
}

// EvaluateTool enforces the strict personal vs. work tool boundary (Rule A5).
// In work mode, non-WorkSafe tools are unconditionally blocked even if a manifest
// omits them from BlockedTools.
func EvaluateTool(profile ModeManifest, tool ToolSpec) PolicyDecision {
	if d := EvaluateComponent(profile, tool.Component); !d.Allowed {
		return d
	}
	if slices.Contains(profile.BlockedTools, tool.ID) || slices.Contains(profile.BlockedTools, tool.Command) {
		return PolicyDecision{Allowed: false, Reason: workPolicyReason}
	}
	if profile.Name == umbra.ModeWork && !tool.WorkSafe {
		return PolicyDecision{Allowed: false, Reason: workPolicyReason}
	}
	return PolicyDecision{Allowed: true}
}

// EvaluatePackage enforces the personal vs. work boundary on OS packages.
func EvaluatePackage(profile ModeManifest, pkg PackageSpec) PolicyDecision {
	if d := EvaluateComponent(profile, pkg.Component); !d.Allowed {
		return d
	}
	if profile.Name == umbra.ModeWork && !pkg.WorkSafe {
		return PolicyDecision{Allowed: false, Reason: workPolicyReason}
	}
	return PolicyDecision{Allowed: true}
}

// EvaluateConfig enforces the personal vs. work boundary on config deployments.
func EvaluateConfig(profile ModeManifest, cfg ConfigSpec) PolicyDecision {
	if d := EvaluateComponent(profile, cfg.Component); !d.Allowed {
		return d
	}
	if profile.Name == umbra.ModeWork && !cfg.WorkSafe {
		return PolicyDecision{Allowed: false, Reason: workPolicyReason}
	}
	return PolicyDecision{Allowed: true}
}

// EvaluateOSHook enforces the personal vs. work boundary on OS-level hooks.
func EvaluateOSHook(profile ModeManifest, hook OSHookSpec) PolicyDecision {
	if d := EvaluateComponent(profile, hook.Component); !d.Allowed {
		return d
	}
	if profile.Name == umbra.ModeWork && !hook.WorkSafe {
		return PolicyDecision{Allowed: false, Reason: workPolicyReason}
	}
	return PolicyDecision{Allowed: true}
}

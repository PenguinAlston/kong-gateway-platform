package service

import "github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"

// LiveSync reports whether saves in this environment push Kong immediately.
// Production keeps desired state in the platform database until Deploy.
// Development and staging keep labeled or existing fast-apply.
func LiveSync(env string) bool {
	normalized, err := NormalizeEnv(env)
	if err != nil {
		return false
	}
	return normalized != "prod"
}

// FastApply reports whether the environment is labeled as development fast-apply.
func FastApply(env string) bool {
	normalized, err := NormalizeEnv(env)
	if err != nil {
		return false
	}
	return normalized == "dev"
}

// EnvironmentInfo is the console contract for save and deploy semantics.
func EnvironmentInfo() []model.EnvironmentStatus {
	return []model.EnvironmentStatus{
		{Name: "dev", Description: "Development", LiveSync: true, FastApply: true, DeployRequired: false, Snapshots: "point-in-time"},
		{Name: "staging", Description: "Staging", LiveSync: true, FastApply: false, DeployRequired: false, Snapshots: "point-in-time"},
		{Name: "prod", Description: "Production", LiveSync: false, FastApply: false, DeployRequired: true, Snapshots: "desired-state"},
	}
}

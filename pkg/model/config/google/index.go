package google

// Config defines Google Cloud-related configuration.
type Config struct {
	// DefaultRegion contains configuration for the default Google Cloud region.
	DefaultRegion *string `yaml:"defaultRegion,omitempty"`
	// Projects contains configuration for specific Google Cloud projects.
	Projects map[string]*Project `yaml:"projects,omitempty"`
	// AllowHMACKeys indicates whether HMAC keys are allowed.
	AllowHMACKeys *bool `yaml:"allowHmacKeys,omitempty"`
}

// Project defines configuration for a specific Google Cloud project.
type Project struct {
	// OIDC selects the Workload Identity Pools of the project, none if unset.
	OIDC *OIDC `yaml:"oidc,omitempty"`
}

// OIDC defines which Workload Identity Pools a project has.
type OIDC struct {
	// GitHub creates the pool and provider for GitHub Actions, defaults to false.
	GitHub *bool `yaml:"github,omitempty"`
}

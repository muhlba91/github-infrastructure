package scaleway

import (
	"fmt"
	"maps"
	"slices"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"

	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
	scalewayConf "github.com/muhlba91/github-infrastructure/pkg/model/config/scaleway"
)

// ValidateProjects fails if a repository references a project which is not configured. Skipping such a repository
// would delete its resources.
// repositories: List of repository configurations.
// scalewayConfig: Scaleway configuration details.
func ValidateProjects(repositories []*repoConf.Config, scalewayConfig *scalewayConf.Config) error {
	for _, repository := range repositories {
		permissions := defaults.GetOrDefault(repository.AccessPermissions, repoConf.AccessPermissionsConfig{})
		access := permissions.Scaleway
		if access == nil {
			continue
		}

		if access.Project == nil || *access.Project == "" {
			return fmt.Errorf("repository %q configures scaleway access without a project", repository.Name)
		}

		projects := append([]string{*access.Project}, slices.Sorted(maps.Keys(access.LinkedProjects))...)
		for _, project := range projects {
			if scalewayConfig.Projects[project] == nil {
				return fmt.Errorf("repository %q references unconfigured project %q", repository.Name, project)
			}
		}
	}

	return nil
}

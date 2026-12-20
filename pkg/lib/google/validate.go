package google

import (
	"fmt"
	"maps"
	"slices"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"

	googleConf "github.com/muhlba91/github-infrastructure/pkg/model/config/google"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

// ValidateProjects fails if a repository references a project which is not configured, or its default project has no
// GitHub identity pool. Skipping such a repository would delete its resources.
// repositories: List of repository configurations.
// gcpConfig: Google Cloud configuration details.
func ValidateProjects(repositories []*repoConf.Config, gcpConfig *googleConf.Config) error {
	for _, repository := range repositories {
		permissions := defaults.GetOrDefault(repository.AccessPermissions, repoConf.AccessPermissionsConfig{})
		access := permissions.Google
		if access == nil {
			continue
		}

		if access.Project == nil || *access.Project == "" {
			return fmt.Errorf("repository %q configures google access without a project", repository.Name)
		}

		if !githubOIDCEnabled(gcpConfig.Projects[*access.Project]) {
			return fmt.Errorf(
				"repository %q references project %q without oidc.github enabled",
				repository.Name,
				*access.Project,
			)
		}

		for _, project := range additionalProjects(access) {
			if _, ok := gcpConfig.Projects[project]; !ok {
				return fmt.Errorf("repository %q references unconfigured project %q", repository.Name, project)
			}
		}
	}

	return nil
}

// additionalProjects returns the linked projects and the projects of the service account roles, sorted.
// access: Google access configuration of the repository.
func additionalProjects(access *repoConf.GoogleAccessConfig) []string {
	projects := slices.Collect(maps.Keys(access.LinkedProjects))
	for _, account := range access.ServiceAccounts {
		projects = slices.AppendSeq(projects, maps.Keys(account.Roles))
	}
	slices.Sort(projects)
	return projects
}

// githubOIDCEnabled checks if the project enables the GitHub identity pool.
// project: Configuration of the project.
func githubOIDCEnabled(project *googleConf.Project) bool {
	return project != nil && project.OIDC != nil && defaults.GetOrDefault(project.OIDC.GitHub, false)
}

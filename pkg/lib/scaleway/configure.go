package scaleway

import (
	"fmt"
	"maps"
	"slices"

	"github.com/muhlba91/github-infrastructure/pkg/lib/secrets"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	scw "github.com/pulumiverse/pulumi-scaleway/sdk/go/scaleway"
	"github.com/rs/zerolog/log"

	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
	scalewayConf "github.com/muhlba91/github-infrastructure/pkg/model/config/scaleway"
	"github.com/muhlba91/github-infrastructure/pkg/model/scaleway"
)

// Configure sets up Scaleway resources based on the provided configuration.
// ctx: Pulumi context for resource management.
// repositories: List of repository configurations.
// stores: The secret stores (see secrets.ConfigureStores).
// scalewayConfig: Scaleway configuration details.
func Configure(ctx *pulumi.Context,
	repositories []*repoConf.Config,
	stores map[string]*secrets.Store,
	scalewayConfig *scalewayConf.Config,
) (map[string][]string, error) {
	providers, prErr := createProviders(ctx, scalewayConfig)
	if prErr != nil {
		return nil, prErr
	}

	googleRepositoryProjects := createScalewayRepositoryProjects(repositories, scalewayConfig)

	projects := make(map[string][]string)
	for _, repositoryProject := range googleRepositoryProjects {
		pErr := configureProject(
			ctx,
			repositoryProject,
			stores[*repositoryProject.Repository],
			scalewayConfig,
			providers[*repositoryProject.Name],
		)
		if pErr != nil {
			log.Err(pErr).
				Msgf("[scaleway][configure] error configuring Scaleway project for repository: %s", *repositoryProject.Repository)
			return nil, pErr
		}

		projectRepositoryMapping, prmOk := projects[*repositoryProject.Name]
		if !prmOk {
			projectRepositoryMapping = []string{}
		}
		projects[*repositoryProject.Name] = append(projectRepositoryMapping, *repositoryProject.Repository)

		for linkedProject := range repositoryProject.LinkedProjects {
			linkedProjectRepositoryMapping, plpOk := projects[linkedProject]
			if !plpOk {
				linkedProjectRepositoryMapping = []string{}
			}
			projects[linkedProject] = append(linkedProjectRepositoryMapping, *repositoryProject.Repository)
		}
	}

	return projects, nil
}

// createProviders initializes Scaleway providers for each project specified in the configuration.
// ctx: Pulumi context for resource management.
// scalewayConfig: Scaleway configuration details.
func createProviders(ctx *pulumi.Context, scalewayConfig *scalewayConf.Config) (map[string]*scw.Provider, error) {
	providers := make(map[string]*scw.Provider)

	for _, project := range slices.Sorted(maps.Keys(scalewayConfig.Projects)) {
		provider, err := scw.NewProvider(ctx, fmt.Sprintf("scaleway-provider-%s", project), &scw.ProviderArgs{
			OrganizationId: pulumi.String(*scalewayConfig.OrganizationID),
			ProjectId:      pulumi.String(*scalewayConfig.Projects[project]),
		})
		if err != nil {
			log.Err(err).Msgf("[scaleway][configure] error creating provider for project: %s", project)
			return nil, err
		}
		providers[project] = provider
	}

	return providers, nil
}

// createScalewayRepositoryProjects constructs a map of Scaleway repository projects
// based on the provided repository configurations and Scaleway configuration.
// repositories: List of repository configurations.
// scalewayConfig: Scaleway configuration details.
func createScalewayRepositoryProjects(
	repositories []*repoConf.Config,
	scalewayConfig *scalewayConf.Config,
) map[string]*scaleway.RepositoryProject {
	scalewayRepositoryProjects := make(map[string]*scaleway.RepositoryProject)
	for _, repository := range repositories {
		repoAccessPermissions := defaults.GetOrDefault(
			repository.AccessPermissions,
			repoConf.AccessPermissionsConfig{},
		)
		repoAccessPermissionsScaleway := defaults.GetOrDefault(
			repoAccessPermissions.Scaleway,
			repoConf.ScalewayAccessConfig{},
		)

		if repoAccessPermissionsScaleway.Project != nil && *repoAccessPermissionsScaleway.Project != "" {
			project := defaults.GetOrDefault(repoAccessPermissionsScaleway.Project, "")
			region := defaults.GetOrDefault(
				repoAccessPermissionsScaleway.Region,
				*scalewayConfig.DefaultRegion,
			)
			zone := defaults.GetOrDefault(
				repoAccessPermissionsScaleway.Zone,
				*scalewayConfig.DefaultZone,
			)

			repoLinkedProjects := defaults.GetOrDefault(
				&repoAccessPermissionsScaleway.LinkedProjects,
				map[string]repoConf.ScalewayLinkedAccessConfig{},
			)
			linkedProjects := make(map[string]*scaleway.RepositoryLinkedProject)
			for linkedProject, linkedConfig := range repoLinkedProjects {
				linkedProjects[linkedProject] = &scaleway.RepositoryLinkedProject{
					IAMPermissions: linkedConfig.IAMPermissions,
					AccessLevel:    linkedConfig.AccessLevel,
				}
			}

			scalewayRepositoryProjects[repository.Name] = &scaleway.RepositoryProject{
				Repository:     &repository.Name,
				Name:           &project,
				OrganizationID: scalewayConfig.OrganizationID,
				Region:         &region,
				Zone:           &zone,
				IAMPermissions: append(
					repoAccessPermissionsScaleway.IAMPermissions,
					defaultProjectPermissions...,
				),
				LinkedProjects: linkedProjects,
			}
		}
	}

	return scalewayRepositoryProjects
}

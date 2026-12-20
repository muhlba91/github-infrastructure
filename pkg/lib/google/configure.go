package google

import (
	"fmt"
	"maps"
	"slices"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/pulumi/pulumi-gcp/sdk/v10/go/gcp"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/github-infrastructure/pkg/lib/secrets"
	googleConf "github.com/muhlba91/github-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/github-infrastructure/pkg/model/config/repositories"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
	"github.com/muhlba91/github-infrastructure/pkg/model/google"
)

// Configure sets up Google Cloud resources based on the provided configuration.
// ctx: Pulumi context for resource management.
// repositories: List of repository configurations.
// stores: The secret stores (see secrets.ConfigureStores).
// gcpConfig: Google Cloud configuration details.
// repositoriesConfig: Repository configuration details.
func Configure(ctx *pulumi.Context,
	repositories []*repoConf.Config,
	stores map[string]*secrets.Store,
	gcpConfig *googleConf.Config,
	repositoriesConfig *repositories.Config,
) (map[string][]string, error) {
	providers, prErr := createProviders(ctx, gcpConfig)
	if prErr != nil {
		return nil, prErr
	}

	googleRepositoryProjects := createGoogleRepositoryProjects(repositories, gcpConfig)

	enabledServices, enableErr := EnableProjectServices(ctx, googleRepositoryProjects, gcpConfig, providers)
	if enableErr != nil {
		log.Err(enableErr).Msg("[google][configure] error enabling Google Cloud services for repository projects")
		return nil, enableErr
	}

	workloadIdentities, wiErr := ConfigureWorkloadIdentityPools(
		ctx,
		gcpConfig,
		providers,
		enabledServices,
	)
	if wiErr != nil {
		log.Err(wiErr).
			Msg("[google][configure] error configuring Google Cloud Workload Identity Pools for repository projects")
		return nil, wiErr
	}

	projects := make(map[string][]string)
	for _, repositoryProject := range googleRepositoryProjects {
		pErr := configureProject(
			ctx,
			repositoryProject,
			workloadIdentities[*repositoryProject.Name],
			stores[*repositoryProject.Repository],
			repositoriesConfig,
			gcpConfig,
			providers[*repositoryProject.Name],
		)
		if pErr != nil {
			log.Err(pErr).
				Msgf("[google][configure] error configuring Google Cloud resources for repository project: %s", *repositoryProject.Name)
			return nil, pErr
		}

		saErr := createServiceAccounts(ctx, repositoryProject, stores, providers)
		if saErr != nil {
			log.Err(saErr).
				Msgf("[google][configure] error creating service accounts for repository: %s", *repositoryProject.Repository)
			return nil, saErr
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

// createProviders initializes GCP providers for each project specified in the configuration.
// ctx: Pulumi context for resource management.
// gcpConfig: Google Cloud configuration details.
func createProviders(ctx *pulumi.Context, gcpConfig *googleConf.Config) (map[string]*gcp.Provider, error) {
	providers := make(map[string]*gcp.Provider)

	for _, project := range slices.Sorted(maps.Keys(gcpConfig.Projects)) {
		provider, err := gcp.NewProvider(ctx, fmt.Sprintf("gcp-provider-%s", project), &gcp.ProviderArgs{
			Project: pulumi.String(project),
		})
		if err != nil {
			log.Err(err).Msgf("[google][configure] error creating provider for project: %s", project)
			return nil, err
		}
		providers[project] = provider
	}

	return providers, nil
}

// createGoogleRepositoryProjects constructs a map of Google repository projects
// based on the provided repository configurations and GCP configuration.
// repositories: List of repository configurations.
// gcpConfig: Google Cloud configuration details.
func createGoogleRepositoryProjects(
	repositories []*repoConf.Config,
	gcpConfig *googleConf.Config,
) map[string]*google.RepositoryProject {
	googleRepositoryProjects := make(map[string]*google.RepositoryProject)
	for _, repository := range repositories {
		repoAccessPermissions := defaults.GetOrDefault(
			repository.AccessPermissions,
			repoConf.AccessPermissionsConfig{},
		)
		repoAccessPermissionsGoogle := defaults.GetOrDefault(
			repoAccessPermissions.Google,
			repoConf.GoogleAccessConfig{},
		)

		if repoAccessPermissionsGoogle.Project != nil && *repoAccessPermissionsGoogle.Project != "" {
			project := defaults.GetOrDefault(repoAccessPermissionsGoogle.Project, "")
			region := defaults.GetOrDefault(
				repoAccessPermissionsGoogle.Region,
				*gcpConfig.DefaultRegion,
			)

			repoLinkedProjects := defaults.GetOrDefault(
				&repoAccessPermissionsGoogle.LinkedProjects,
				map[string]repoConf.GoogleLinkedAccessConfig{},
			)
			linkedProjects := make(map[string]*google.RepositoryLinkedProject)
			for linkedProject, linkedConfig := range repoLinkedProjects {
				linkedProjects[linkedProject] = &google.RepositoryLinkedProject{
					IAMPermissions: linkedConfig.IAMPermissions,
					AccessLevel:    linkedConfig.AccessLevel,
				}
			}

			enabledServices := slices.Concat(repoAccessPermissionsGoogle.EnabledServices, defaultServices)

			googleRepositoryProjects[repository.Name] = &google.RepositoryProject{
				Repository: &repository.Name,
				Name:       &project,
				Region:     &region,
				IAMPermissions: append(
					repoAccessPermissionsGoogle.IAMPermissions,
					defaultPermissions...,
				),
				EnabledServices: enabledServices,
				LinkedProjects:  linkedProjects,
				HMACKey:         repoAccessPermissionsGoogle.HMACKey,
				SecretManager:   repoAccessPermissionsGoogle.SecretManager,
				ServiceAccounts: repositoryServiceAccounts(repoAccessPermissionsGoogle.ServiceAccounts),
			}
		}
	}

	return googleRepositoryProjects
}

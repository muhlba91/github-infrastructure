package main

import (
	"maps"
	"slices"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/pulumi/pulumi-github/sdk/v6/go/github"
	vaultProvider "github.com/pulumi/pulumi-vault/sdk/v7/go/vault"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/github-infrastructure/pkg/lib/aws"
	"github.com/muhlba91/github-infrastructure/pkg/lib/config"
	ghRepos "github.com/muhlba91/github-infrastructure/pkg/lib/github/repositories"
	"github.com/muhlba91/github-infrastructure/pkg/lib/gitlab"
	"github.com/muhlba91/github-infrastructure/pkg/lib/google"
	"github.com/muhlba91/github-infrastructure/pkg/lib/scaleway"
	"github.com/muhlba91/github-infrastructure/pkg/lib/secrets"
	"github.com/muhlba91/github-infrastructure/pkg/lib/tailscale"
	"github.com/muhlba91/github-infrastructure/pkg/lib/vault"
	awsConf "github.com/muhlba91/github-infrastructure/pkg/model/config/aws"
	googleConf "github.com/muhlba91/github-infrastructure/pkg/model/config/google"
	"github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
	scalewayConf "github.com/muhlba91/github-infrastructure/pkg/model/config/scaleway"
)

// main is the entry point of the Pulumi program.
func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		repositoriesConfig, awsConfig, gcpConfig, scalewayConfig, vaultConfig, repos, err := config.LoadConfig(ctx)
		if err != nil {
			return err
		}

		// validated and looked up here to fail before any repository or cloud resource is registered
		if vErr := validateReferences(repos, awsConfig, gcpConfig, scalewayConfig); vErr != nil {
			log.Err(vErr).Msg("[config] error validating the account and project references")
			return vErr
		}
		owner, uErr := github.GetUser(ctx, &github.GetUserArgs{Username: *repositoriesConfig.Owner})
		if uErr != nil {
			log.Err(uErr).Msgf("[aws][configure] error looking up the repository owner: %s", *repositoriesConfig.Owner)
			return uErr
		}

		// repositories
		githubRepositories, ghErr := ghRepos.Create(ctx, repos, repositoriesConfig)
		if ghErr != nil {
			return ghErr
		}

		// errors are returned from every ApplyT to fail the run: skipped resources would be deleted

		// vault stores
		vaultStores := vault.ConfigureStores(ctx, repos, githubRepositories, repositoriesConfig, vaultConfig)

		// gitlab access
		gitlabs := vaultStores.ApplyT(func(mounts map[string]*vaultProvider.Mount) ([]string, error) {
			return gitlab.Configure(ctx, repos, secrets.ConfigureStores(repos, githubRepositories, mounts))
		})

		// tailscale access
		tailscales := vaultStores.ApplyT(func(mounts map[string]*vaultProvider.Mount) ([]*string, error) {
			return tailscale.Configure(ctx, repos, secrets.ConfigureStores(repos, githubRepositories, mounts))
		})

		// google cloud
		googleAllowedProjects := slices.Sorted(maps.Keys(gcpConfig.Projects))
		googleProjects := vaultStores.ApplyT(func(mounts map[string]*vaultProvider.Mount) (map[string][]string, error) {
			stores := secrets.ConfigureStores(repos, githubRepositories, mounts)
			return google.Configure(ctx, repos, stores, gcpConfig, repositoriesConfig)
		})

		// aws accounts
		awsAllowedAccounts := slices.Collect(maps.Keys(awsConfig.Account))
		slices.Sort(awsAllowedAccounts)
		awsAccounts := vaultStores.ApplyT(func(mounts map[string]*vaultProvider.Mount) (map[string][]string, error) {
			stores := secrets.ConfigureStores(repos, githubRepositories, mounts)
			return aws.Configure(ctx, repos, stores, awsConfig, repositoriesConfig, githubRepositories, owner.Id)
		})

		// scaleway projects
		scalewayAllowedProjects := slices.Collect(maps.Keys(scalewayConfig.Projects))
		slices.Sort(scalewayAllowedProjects)
		scalewayProjects := vaultStores.ApplyT(
			func(mounts map[string]*vaultProvider.Mount) (map[string][]string, error) {
				stores := secrets.ConfigureStores(repos, githubRepositories, mounts)
				return scaleway.Configure(ctx, repos, stores, scalewayConfig)
			},
		)

		// outputs
		ctx.Export("gitlab", pulumi.ToMap(map[string]any{
			"tokens": gitlabs,
		}))
		ctx.Export("tailscale", pulumi.ToMap(map[string]any{
			"clients": tailscales,
		}))
		ctx.Export("google", pulumi.ToMap(map[string]any{
			//nolint:goconst // key duplication intentional
			"allowed": googleAllowedProjects,
			//nolint:goconst // key duplication intentional
			"configured": googleProjects,
		}))
		ctx.Export("scaleway", pulumi.ToMap(map[string]any{
			"allowed":    scalewayAllowedProjects,
			"configured": scalewayProjects,
		}))
		ctx.Export("aws", pulumi.ToMap(map[string]any{
			"allowed":    awsAllowedAccounts,
			"configured": awsAccounts,
		}))
		ctx.Export("vault", pulumi.ToMap(map[string]any{
			"projects": vaultStores.ApplyT(func(stores map[string]*vaultProvider.Mount) []string {
				return slices.Collect(maps.Keys(stores))
			}),
		}))
		exportRepositories(ctx, repos, githubRepositories)

		return nil
	})
}

// validateReferences fails if a repository references an account or project which is not configured for its access.
// repos: A slice of repository configurations.
// awsConfig: AWS configuration details.
// gcpConfig: Google Cloud configuration details.
// scalewayConfig: Scaleway configuration details.
func validateReferences(
	repos []*repository.Config,
	awsConfig *awsConf.Config,
	gcpConfig *googleConf.Config,
	scalewayConfig *scalewayConf.Config,
) error {
	if err := aws.ValidateIdentityProviders(repos, awsConfig); err != nil {
		return err
	}
	if gErr := google.ValidateProjects(repos, gcpConfig); gErr != nil {
		return gErr
	}
	return scaleway.ValidateProjects(repos, scalewayConfig)
}

// exportRepositories exports a summary of the configured repositories and their access permissions.
// ctx: The Pulumi context used for exporting outputs.
// repos: A slice of repository configurations to be summarized.
// githubRepositories: A map of GitHub repository resources keyed by repository name.
func exportRepositories(
	ctx *pulumi.Context,
	repos []*repository.Config,
	githubRepositories map[string]*github.Repository,
) {
	repositories := make(map[string]map[string]any)
	for _, repo := range repos {
		repositories[repo.Name] = make(map[string]any)
		repositories[repo.Name]["gitlab"] = repo.AccessPermissions != nil &&
			repo.AccessPermissions.GitLab != nil &&
			len(repo.AccessPermissions.GitLab.Scopes) > 0
		repositories[repo.Name]["google"] = repo.AccessPermissions != nil &&
			repo.AccessPermissions.Google != nil &&
			repo.AccessPermissions.Google.Project != nil
		repositories[repo.Name]["gcs"] = repo.AccessPermissions != nil &&
			repo.AccessPermissions.Google != nil &&
			defaults.GetOrDefault(repo.AccessPermissions.Google.HMACKey, false)
		repositories[repo.Name]["aws"] = repo.AccessPermissions != nil &&
			repo.AccessPermissions.Aws != nil &&
			repo.AccessPermissions.Aws.Account != nil
		repositories[repo.Name]["vault"] = defaults.GetOrDefault(repo.ManageLifecycle, true) &&
			repo.AccessPermissions != nil &&
			repo.AccessPermissions.Vault != nil &&
			defaults.GetOrDefault(repo.AccessPermissions.Vault.Enabled, true)
		repositories[repo.Name]["githubSecrets"] = repo.AccessPermissions != nil &&
			repo.AccessPermissions.GitHubSecrets != nil &&
			defaults.GetOrDefault(repo.AccessPermissions.GitHubSecrets.Enabled, false)
		repositories[repo.Name]["tailscale"] = repo.AccessPermissions != nil &&
			defaults.GetOrDefault(repo.AccessPermissions.Tailscale, false)
	}

	// depends on the repositories: the import check reads this output, which must not list a repository that failed
	names := make([]any, 0, len(githubRepositories))
	for _, name := range slices.Sorted(maps.Keys(githubRepositories)) {
		names = append(names, githubRepositories[name].Name)
	}
	ctx.Export("repositories", pulumi.All(names...).ApplyT(func([]any) map[string]map[string]any {
		return repositories
	}))
}

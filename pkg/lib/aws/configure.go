package aws

import (
	"fmt"

	"github.com/muhlba91/github-infrastructure/pkg/lib/secrets"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws"
	"github.com/pulumi/pulumi-github/sdk/v6/go/github"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	awsModel "github.com/muhlba91/github-infrastructure/pkg/model/aws"
	awsConf "github.com/muhlba91/github-infrastructure/pkg/model/config/aws"
	"github.com/muhlba91/github-infrastructure/pkg/model/config/repositories"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

// Configure sets up AWS resources based on the provided configuration.
// ctx: Pulumi context for resource management.
// repositories: List of repository configurations.
// stores: The secret stores (see secrets.ConfigureStores).
// awsConfig: AWS configuration details.
// repositoriesConfig: Repository configuration details.
// githubRepositories: A map of GitHub repository resources keyed by repository name.
// ownerID: Numeric ID of the repository owner.
func Configure(ctx *pulumi.Context,
	repositories []*repoConf.Config,
	stores map[string]*secrets.Store,
	awsConfig *awsConf.Config,
	repositoriesConfig *repositories.Config,
	githubRepositories map[string]*github.Repository,
	ownerID string,
) (map[string][]string, error) {
	providers, pErr := createProviders(ctx, awsConfig)
	if pErr != nil {
		log.Err(pErr).Msg("[aws][configure] error creating AWS providers")
		return nil, pErr
	}

	awsRepositoryAccounts := createAWSRepositoryAccounts(repositories, awsConfig)

	identityProviderArns, ipErr := ConfigureIdentityProviders(ctx, awsConfig, providers)
	if ipErr != nil {
		log.Err(ipErr).Msg("[aws][configure] error configuring AWS IAM Identity Providers")
		return nil, ipErr
	}

	accounts := make(map[string][]string)
	for _, repositoryAccount := range awsRepositoryAccounts {
		_, iamErr := createAccountIAM(
			ctx,
			repositoryAccount,
			*identityProviderArns[*repositoryAccount.ID],
			ownerID,
			githubRepositories[*repositoryAccount.Repository].RepoId,
			stores[*repositoryAccount.Repository],
			repositoriesConfig,
			awsConfig.SSO,
			providers[*repositoryAccount.ID],
		)
		if iamErr != nil {
			log.Err(iamErr).
				Msgf("[aws][account] error configuring AWS IAM for repository account: %s", *repositoryAccount.Repository)
			return nil, iamErr
		}

		accountRepositoryMapping, armOk := accounts[*repositoryAccount.ID]
		if !armOk {
			accountRepositoryMapping = []string{}
		}
		accounts[*repositoryAccount.ID] = append(accountRepositoryMapping, *repositoryAccount.Repository)
	}

	return accounts, nil
}

// createProviders initializes AWS providers for each account defined in the AWS configuration.
// ctx: Pulumi context for resource management.
// awsConfig: AWS configuration details.
func createProviders(ctx *pulumi.Context, awsConfig *awsConf.Config) (map[string]*aws.Provider, error) {
	providers := make(map[string]*aws.Provider)

	for account, config := range awsConfig.Account {
		provider, err := aws.NewProvider(ctx, fmt.Sprintf("aws-provider-%s", account), &aws.ProviderArgs{
			AssumeRoles: &aws.ProviderAssumeRoleArray{
				&aws.ProviderAssumeRoleArgs{
					RoleArn:    pulumi.String(*config.RoleARN),
					ExternalId: pulumi.String(*config.ExternalID),
				},
			},
		})
		if err != nil {
			return nil, err
		}
		providers[account] = provider
	}

	return providers, nil
}

// createAWSRepositoryAccounts constructs a mapping of repository names to their corresponding AWS account configurations.
// repositories: List of repository configurations.
// awsConfig: AWS configuration details.
func createAWSRepositoryAccounts(
	repositories []*repoConf.Config,
	awsConfig *awsConf.Config,
) map[string]*awsModel.RepositoryAccount {
	awsRepositoryAccounts := make(map[string]*awsModel.RepositoryAccount)
	for _, repository := range repositories {
		repoAccessPermissions := defaults.GetOrDefault(
			repository.AccessPermissions,
			repoConf.AccessPermissionsConfig{},
		)
		repoAccessPermissionsAws := defaults.GetOrDefault(
			repoAccessPermissions.Aws,
			repoConf.AwsAccessConfig{},
		)

		if repoAccessPermissionsAws.Account != nil && *repoAccessPermissionsAws.Account != "" {
			account := defaults.GetOrDefault(repoAccessPermissionsAws.Account, "")
			region := defaults.GetOrDefault(
				repoAccessPermissionsAws.Region,
				*awsConfig.DefaultRegion,
			)

			awsRepositoryAccounts[repository.Name] = &awsModel.RepositoryAccount{
				Repository: &repository.Name,
				ID:         &account,
				Region:     &region,
				IAMPermissions: append(
					repoAccessPermissionsAws.IAMPermissions,
					defaultPermissions...,
				),
			}
		}
	}

	return awsRepositoryAccounts
}

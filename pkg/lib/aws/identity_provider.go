package aws

import (
	"fmt"

	"github.com/muhlba91/pulumi-shared-library/pkg/util/defaults"
	"github.com/muhlba91/pulumi-shared-library/pkg/util/metadata"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/iam"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/github-infrastructure/pkg/lib/config"
	awsConf "github.com/muhlba91/github-infrastructure/pkg/model/config/aws"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

const (
	// gitlabURL is the issuer URL of GitLab CI, which is also the audience of its ID tokens.
	gitlabURL = "https://gitlab.com"
	// placeholderThumbprint fills the required field: AWS verifies both issuers against its own trusted CAs.
	placeholderThumbprint = "ffffffffffffffffffffffffffffffffffffffff"
)

// ValidateIdentityProviders fails if a repository references an account which is not configured or has no GitHub
// identity provider.
// repositories: List of repository configurations.
// awsConfig: AWS configuration details.
func ValidateIdentityProviders(repositories []*repoConf.Config, awsConfig *awsConf.Config) error {
	for _, repository := range repositories {
		permissions := defaults.GetOrDefault(repository.AccessPermissions, repoConf.AccessPermissionsConfig{})
		if permissions.Aws == nil {
			continue
		}

		account := permissions.Aws.Account
		if account == nil || *account == "" {
			return fmt.Errorf("repository %q configures aws access without an account", repository.Name)
		}

		if !githubOIDCEnabled(awsConfig.Account[*account]) {
			return fmt.Errorf(
				"repository %q references account %q without oidc.github enabled",
				repository.Name,
				*account,
			)
		}
	}

	return nil
}

// ConfigureIdentityProviders sets up the identity providers which the AWS accounts enable.
// ctx: Pulumi context for resource management.
// awsConfig: AWS configuration details.
// providers: Mapping of AWS providers for each account.
func ConfigureIdentityProviders(ctx *pulumi.Context,
	awsConfig *awsConf.Config,
	providers map[string]*aws.Provider,
) (map[string]*pulumi.StringOutput, error) {
	identityArns := make(map[string]*pulumi.StringOutput)

	for account, accountConfig := range awsConfig.Account {
		if githubOIDCEnabled(accountConfig) {
			oidc, oErr := createAccountGitHubOidc(ctx, account, providers[account])
			if oErr != nil {
				log.Err(oErr).
					Msgf("[aws][identity-provider] error creating AWS IAM Identity Provider for account: %s", account)
				return nil, oErr
			}
			identityArns[account] = oidc
		}

		if gitlabOIDCEnabled(accountConfig) {
			if glErr := createAccountGitLabOidc(ctx, account, providers[account]); glErr != nil {
				log.Err(glErr).
					Msgf("[aws][identity-provider] error creating GitLab identity provider for account: %s", account)
				return nil, glErr
			}
		}
	}

	return identityArns, nil
}

// githubOIDCEnabled checks if the account enables the GitHub identity provider.
// account: Configuration of the account.
func githubOIDCEnabled(account *awsConf.Account) bool {
	return account != nil && account.OIDC != nil && defaults.GetOrDefault(account.OIDC.GitHub, false)
}

// gitlabOIDCEnabled checks if the account enables the GitLab identity provider.
// account: Configuration of the account.
func gitlabOIDCEnabled(account *awsConf.Account) bool {
	return account != nil && account.OIDC != nil && defaults.GetOrDefault(account.OIDC.GitLab, false)
}

// createAccountGitHubOidc sets up an AWS IAM OpenID Connect Provider for GitHub Actions in the specified AWS account.
// ctx: Pulumi context for resource management.
// account: AWS account identifier.
// provider: AWS provider configured for the specified account.
func createAccountGitHubOidc(ctx *pulumi.Context,
	account string,
	provider *aws.Provider,
) (*pulumi.StringOutput, error) {
	tags := config.CommonLabels()
	tags["purpose"] = "github-actions"

	identityProvider, err := iam.NewOpenIdConnectProvider(
		ctx,
		fmt.Sprintf("aws-iam-identity-provider-%s", account),
		&iam.OpenIdConnectProviderArgs{
			Url:           pulumi.String("https://token.actions.githubusercontent.com"),
			ClientIdLists: pulumi.StringArray{pulumi.String("sts.amazonaws.com")},
			ThumbprintLists: pulumi.StringArray{
				pulumi.String(placeholderThumbprint),
			},
			Tags: metadata.LabelsToStringMap(tags),
		},
		pulumi.Provider(provider),
	)
	if err != nil {
		log.Err(err).Msgf("[aws][identity-provider] error creating AWS IAM Identity Provider for account: %s", account)
		return nil, err
	}

	return &identityProvider.Arn, nil
}

// createAccountGitLabOidc sets up an AWS IAM OpenID Connect Provider for GitLab CI in the specified AWS account.
// ctx: Pulumi context for resource management.
// account: AWS account identifier.
// provider: AWS provider configured for the specified account.
func createAccountGitLabOidc(ctx *pulumi.Context, account string, provider *aws.Provider) error {
	tags := config.CommonLabels()
	tags["purpose"] = "gitlab-ci"

	_, err := iam.NewOpenIdConnectProvider(
		ctx,
		fmt.Sprintf("aws-iam-identity-provider-gitlab-%s", account),
		&iam.OpenIdConnectProviderArgs{
			Url:           pulumi.String(gitlabURL),
			ClientIdLists: pulumi.StringArray{pulumi.String(gitlabURL)},
			ThumbprintLists: pulumi.StringArray{
				pulumi.String(placeholderThumbprint),
			},
			Tags: metadata.LabelsToStringMap(tags),
		},
		pulumi.Provider(provider),
	)

	return err
}

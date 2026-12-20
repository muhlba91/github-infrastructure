package aws

import (
	"encoding/json"
	"fmt"

	"github.com/muhlba91/github-infrastructure/pkg/lib/secrets"

	libPolicy "github.com/muhlba91/pulumi-shared-library/pkg/lib/aws/iam/policy"
	libRole "github.com/muhlba91/pulumi-shared-library/pkg/lib/aws/iam/role"
	"github.com/muhlba91/pulumi-shared-library/pkg/lib/random"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/iam"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/github-infrastructure/pkg/lib/config"
	awsModel "github.com/muhlba91/github-infrastructure/pkg/model/aws"
	awsConf "github.com/muhlba91/github-infrastructure/pkg/model/config/aws"
	"github.com/muhlba91/github-infrastructure/pkg/model/config/repositories"
)

// createAccountIAM creates AWS IAM roles for Continuous Integration for the specified repository account.
// ctx: Pulumi context for resource management.
// account: The repository account configuration.
// identityProviderArn: ARN of the AWS IAM Identity Provider for GitHub OIDC.
// ownerID: Numeric ID of the repository owner.
// repositoryID: Numeric ID of the repository.
// store: The repository's secret store.
// repositoriesConfig: Configuration for the GitHub repositories.
// sso: The IAM Identity Center configuration trusted by the role, nil for none.
// provider: AWS provider configured for the specific account.
func createAccountIAM(ctx *pulumi.Context,
	account *awsModel.RepositoryAccount,
	identityProviderArn pulumi.StringOutput,
	ownerID string,
	repositoryID pulumi.IntOutput,
	store *secrets.Store,
	repositoriesConfig *repositories.Config,
	sso *awsConf.SSO,
	provider *aws.Provider,
) (*iam.Role, error) {
	tags := config.CommonLabels()
	tags["repository"] = *account.Repository
	tags["purpose"] = "github-repository"

	truncatedRepository := (*account.Repository)[:min(maxRepositoryLength, len(*account.Repository))]

	ciPostfix, ciPfErr := random.CreateString(
		ctx,
		fmt.Sprintf("random-string-aws-iam-role-ci-%s-%s", *account.Repository, *account.ID),
		&random.StringOptions{
			Length:  postfixLength,
			Special: false,
		},
	)
	if ciPfErr != nil {
		log.Err(ciPfErr).
			Msgf("[aws][iam] error creating random string for AWS IAM role postfix for repository: %s", *account.Repository)
		return nil, ciPfErr
	}

	role, rErr := createRole(
		ctx,
		account,
		identityProviderArn,
		ownerID,
		repositoryID,
		repositoriesConfig,
		tags,
		truncatedRepository,
		ciPostfix.Text,
		sso,
		provider,
	)
	if rErr != nil {
		log.Err(rErr).Msgf("[aws][iam] error creating AWS IAM role for repository: %s", *account.Repository)
		return nil, rErr
	}

	stErr := store.Write(ctx, "aws", pulumi.StringMap{
		"identity_role_arn": role.Arn,
		"region":            pulumi.String(*account.Region),
	})
	if stErr != nil {
		log.Err(stErr).Msgf("[aws][iam] error storing AWS secrets for repository: %s", *account.Repository)
		return nil, stErr
	}

	return role, nil
}

// createRole creates an AWS IAM role for Continuous Integration for the specified repository account.
// ctx: Pulumi context for resource management.
// account: The repository account configuration.
// identityProviderArn: ARN of the AWS IAM Identity Provider for GitHub OIDC.
// ownerID: Numeric ID of the repository owner.
// repositoryID: Numeric ID of the repository.
// repositoriesConfig: Configuration for the GitHub repositories.
// tags: Tags to be applied to the IAM role.
// truncatedRepository: Truncated name of the repository for naming purposes.
// ciPostfix: Random postfix for ensuring unique role names.
// sso: The IAM Identity Center configuration trusted by the role, nil for none.
// provider: AWS provider configured for the specific account.
func createRole(ctx *pulumi.Context,
	account *awsModel.RepositoryAccount,
	identityProviderArn pulumi.StringOutput,
	ownerID string,
	repositoryID pulumi.IntOutput,
	repositoriesConfig *repositories.Config,
	tags map[string]string,
	truncatedRepository string,
	ciPostfix pulumi.StringOutput,
	sso *awsConf.SSO,
	provider *aws.Provider,
) (*iam.Role, error) {
	roleDoc, _ := pulumi.All(identityProviderArn, repositoryID).ApplyT(func(args []any) (string, error) {
		arn, _ := args[0].(string)
		id, _ := args[1].(int)
		doc, err := json.Marshal(trustPolicy(arn, *repositoriesConfig.Owner, ownerID, *account.Repository, id, sso))
		return string(doc), err
	}).(pulumi.StringOutput)

	role, rErr := libRole.Create(
		ctx,
		fmt.Sprintf("ci-%s-%s", *account.Repository, *account.ID),
		&libRole.CreateOptions{
			Name:             pulumi.Sprintf("ci-%s-%s", truncatedRepository, ciPostfix),
			Description:      pulumi.String(fmt.Sprintf("GitHub Repository: %s", *account.Repository)),
			AssumeRolePolicy: roleDoc,
			Labels:           tags,
			PulumiOptions: []pulumi.ResourceOption{
				pulumi.Provider(provider),
				pulumi.Aliases([]pulumi.Alias{
					{Name: pulumi.String(fmt.Sprintf("aws-iam-role-ci-%s-%s", *account.Repository, *account.ID))},
				}),
			},
		},
	)
	if rErr != nil {
		log.Err(rErr).Msgf("[aws][iam] error creating AWS IAM role for repository: %s", *account.Repository)
		return nil, rErr
	}

	policyDoc, _ := json.Marshal(permissionsPolicy(account.IAMPermissions))
	policy, pErr := libPolicy.Create(
		ctx,
		fmt.Sprintf("ci-%s-%s", *account.Repository, *account.ID),
		&libPolicy.CreateOptions{
			Name:        pulumi.Sprintf("ci-%s-%s", truncatedRepository, ciPostfix),
			Description: pulumi.String(fmt.Sprintf("GitHub Repository: %s", *account.Repository)),
			Policy:      pulumi.String(policyDoc),
			Labels:      tags,
			PulumiOptions: []pulumi.ResourceOption{
				pulumi.Provider(provider),
				pulumi.DependsOn([]pulumi.Resource{
					role,
				}),
				pulumi.Aliases([]pulumi.Alias{
					{
						Name: pulumi.String(
							fmt.Sprintf("aws-iam-role-ci-policy-%s-%s", *account.Repository, *account.ID),
						),
					},
				}),
			},
		},
	)
	if pErr != nil {
		log.Err(pErr).Msgf("[aws][iam] error creating AWS IAM policy for repository: %s", *account.Repository)
		return nil, pErr
	}

	_, paErr := libRole.CreateRolePolicyAttachment(
		ctx,
		fmt.Sprintf("ci-%s-%s", *account.Repository, *account.ID),
		&libRole.CreateRolePolicyAttachmentOptions{
			Role:      role.Name,
			PolicyArn: policy.Arn,
			PulumiOptions: []pulumi.ResourceOption{
				pulumi.Provider(provider),
				pulumi.DependsOn([]pulumi.Resource{
					role,
					policy,
				}),
				pulumi.Aliases([]pulumi.Alias{
					{Name: pulumi.String(
						fmt.Sprintf("aws-iam-role-ci-policy-attachment-%s-%s", *account.Repository, *account.ID),
					)},
				}),
			},
		},
	)
	if paErr != nil {
		log.Err(paErr).Msgf("[aws][iam] error attaching AWS IAM policy to role for repository: %s", *account.Repository)
		return nil, paErr
	}

	return role, nil
}

// permissionsPolicy builds the policy document which allows the actions on all resources.
// actions: The allowed IAM actions.
func permissionsPolicy(actions []string) map[string]any {
	return map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{
			{
				"Effect":   "Allow",
				"Action":   actions,
				"Resource": "*",
			},
		},
	}
}

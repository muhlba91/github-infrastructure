package vault

import (
	"encoding/json"
	"fmt"

	ghSecret "github.com/muhlba91/pulumi-shared-library/pkg/lib/github/actions/secret"
	vaultSecret "github.com/muhlba91/pulumi-shared-library/pkg/lib/vault/secret"
	"github.com/muhlba91/pulumi-shared-library/pkg/util/template"
	"github.com/pulumi/pulumi-github/sdk/v6/go/github"
	"github.com/pulumi/pulumi-vault/sdk/v7/go/vault"
	"github.com/pulumi/pulumi-vault/sdk/v7/go/vault/jwt"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/rs/zerolog/log"

	"github.com/muhlba91/github-infrastructure/pkg/lib/config"
	"github.com/muhlba91/github-infrastructure/pkg/model/config/repositories"
	"github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
	vaultConf "github.com/muhlba91/github-infrastructure/pkg/model/config/vault"
)

// defaultTokenTTL is the default time-to-live for Vault tokens issued to GitHub repositories.
const defaultTokenTTL = 1 * 60 * 60

// createAuth creates a JWT authentication backend role in Vault for the given GitHub repository.
// ctx: The Pulumi context.
// repository: The repository configuration.
// mount: The Vault mount where the auth backend is enabled.
// githubRepository: The GitHub repository resource.
// repositoriesConfig: The overall repositories configuration.
// vaultConfig: The Vault configuration.
func createAuth(
	ctx *pulumi.Context,
	repository *repository.Config,
	mount *vault.Mount,
	githubRepository *github.Repository,
	repositoriesConfig *repositories.Config,
	vaultConfig *vaultConf.Config,
) (*jwt.AuthBackendRole, error) {
	perr := createPolicy(ctx, repository)
	if perr != nil {
		log.Err(perr).Msgf("[vault][auth] error creating Vault policy for repository: %s", repository.Name)
		return nil, perr
	}

	if arErr := createAppRoles(ctx, repository); arErr != nil {
		log.Err(arErr).Msgf("[vault][auth] error creating Vault AppRoles for repository: %s", repository.Name)
		return nil, arErr
	}

	if trErr := createTokenRoles(ctx, repository); trErr != nil {
		log.Err(trErr).Msgf("[vault][auth] error creating Vault token roles for repository: %s", repository.Name)
		return nil, trErr
	}

	vaultAddr := repository.AccessPermissions.Vault.Address
	if vaultAddr == nil || *vaultAddr == "" {
		vaultAddr = vaultConfig.Address
	}

	jwtRole, abrErr := jwt.NewAuthBackendRole(
		ctx,
		fmt.Sprintf("vault-jwt-github-role-%s", repository.Name),
		&jwt.AuthBackendRoleArgs{
			Backend:  pulumi.String("github"),
			RoleType: pulumi.String("jwt"),
			RoleName: pulumi.String(fmt.Sprintf("github-%s", repository.Name)),
			TokenPolicies: pulumi.StringArray{
				pulumi.String(fmt.Sprintf("github-%s", repository.Name)),
			},
			TokenTtl: pulumi.Int(defaultTokenTTL),
			BoundAudiences: pulumi.StringArray{
				pulumi.String(fmt.Sprintf("https://github.com/%s", *repositoriesConfig.Owner)),
			},
			UserClaim: pulumi.String("repository"),
			BoundClaims: pulumi.StringMap{
				"repository": pulumi.String(fmt.Sprintf("%s/%s", *repositoriesConfig.Owner, repository.Name)),
			},
		},
		pulumi.Provider(config.VaultProvider),
	)
	if abrErr != nil {
		log.Err(abrErr).
			Msgf("[vault][auth] error creating Vault JWT auth backend role for repository: %s", repository.Name)
		return nil, abrErr
	}

	scErr := createSecrets(ctx, repository.Name, mount, jwtRole, githubRepository, vaultAddr)
	if scErr != nil {
		log.Err(scErr).Msgf("[vault][auth] error creating secrets for repository: %s", repository.Name)
		return nil, scErr
	}

	return jwtRole, nil
}

// createPolicy creates a Vault policy for the given GitHub repository.
// ctx: The Pulumi context.
// repository: The repository configuration.
func createPolicy(ctx *pulumi.Context, repository *repository.Config) error {
	additionalPaths := []map[string]string{}
	if repository.AccessPermissions != nil && repository.AccessPermissions.Vault != nil &&
		repository.AccessPermissions.Vault.AdditionalMounts != nil {
		for _, mount := range repository.AccessPermissions.Vault.AdditionalMounts {
			additionalPaths = append(additionalPaths, map[string]string{
				policyPathKey:        mount.Path,
				policyPermissionsKey: quotePermissions(mount.Permissions),
			})
		}
	}

	roles := []map[string]string{}
	_, names := appRoles(repository)
	for _, name := range names {
		roles = append(roles, map[string]string{
			"backend": appRoleBackend,
			"name":    name,
		})
	}

	policy, prError := template.Render("assets/vault/policy.hcl.tpl", map[string]any{
		"repository":      repository.Name,
		"additionalPaths": additionalPaths,
		"appRoles":        roles,
	})
	if prError != nil {
		log.Err(prError).Msgf("[vault][auth] error rendering Vault policy template for repository: %s", repository.Name)
		return prError
	}

	_, polErr := vault.NewPolicy(ctx, fmt.Sprintf("vault-policy-github-%s", repository.Name), &vault.PolicyArgs{
		Name:   pulumi.String(fmt.Sprintf("github-%s", repository.Name)),
		Policy: pulumi.String(policy),
	}, pulumi.Provider(config.VaultProvider))
	if polErr != nil {
		log.Err(polErr).Msgf("[vault][auth] error creating Vault policy for repository: %s", repository.Name)
		return polErr
	}

	return nil
}

// createSecrets creates the necessary secrets in Vault and GitHub Actions for the given repository.
// ctx: The Pulumi context.
// repository: The repository name.
// mount: The Vault mount where the auth backend is enabled.
// jwtRole: The JWT authentication backend role in Vault.
// githubRepository: The GitHub repository resource.
// vaultAddr: The address of the Vault server.
func createSecrets(
	ctx *pulumi.Context,
	repository string,
	mount *vault.Mount,
	jwtRole *jwt.AuthBackendRole,
	githubRepository *github.Repository,
	vaultAddr *string,
) error {
	// not read from the resources' outputs: an error inside an ApplyT on them would not fail the run
	roleName := fmt.Sprintf("github-%s", repository)
	value, mErr := json.Marshal(map[string]string{
		"address": *vaultAddr,
		"role":    roleName,
		"path":    "github",
	})
	if mErr != nil {
		log.Err(mErr).Msgf("[vault][auth] error encoding the Vault secret for the role: %s", roleName)
		return mErr
	}

	_, vsErr := vaultSecret.Create(ctx, &vaultSecret.CreateOptions{
		Path:  MountPath(repository),
		Key:   "vault",
		Value: pulumi.String(value),
		PulumiOptions: []pulumi.ResourceOption{
			pulumi.Provider(config.VaultProvider),
			pulumi.DependsOn([]pulumi.Resource{
				mount,
			}),
		},
	})
	if vsErr != nil {
		log.Err(vsErr).Msgf("[vault][auth] error creating Vault secret for the role: %s", roleName)
		return vsErr
	}

	actionsSecrets := []struct {
		key   string
		value pulumi.StringInput
	}{
		{key: "VAULT_ADDR", value: pulumi.String(*vaultAddr)},
		{key: "VAULT_ROLE", value: jwtRole.RoleName},
		{key: "VAULT_PATH", value: pulumi.String("github")},
	}
	for _, actionsSecret := range actionsSecrets {
		asErr := createActionsSecret(ctx, githubRepository, actionsSecret.key, actionsSecret.value)
		if asErr != nil {
			return asErr
		}
	}

	return nil
}

// createActionsSecret creates a GitHub Actions secret for the given repository.
// ctx: The Pulumi context.
// githubRepository: The GitHub repository resource.
// key: The name of the secret.
// value: The value of the secret.
func createActionsSecret(
	ctx *pulumi.Context,
	githubRepository *github.Repository,
	key string,
	value pulumi.StringInput,
) error {
	_, ghErr := ghSecret.Create(ctx, &ghSecret.CreateOptions{
		Key:        key,
		Value:      value,
		Repository: githubRepository,
	})
	if ghErr != nil {
		log.Err(ghErr).Msgf("[vault][auth] error creating GitHub Actions secret: %s", key)
	}

	return ghErr
}

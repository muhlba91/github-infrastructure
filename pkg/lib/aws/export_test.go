package aws

import awsConf "github.com/muhlba91/github-infrastructure/pkg/model/config/aws"

// Exports of unexported identifiers for the external tests (package aws_test).

// DefaultSSOPermissionSet exports defaultSSOPermissionSet.
const DefaultSSOPermissionSet = defaultSSOPermissionSet

// TrustPolicy exports trustPolicy.
// identityProviderArn: ARN of the identity provider.
// owner: Owner of the repository.
// ownerID: Numeric ID of the owner.
// repository: Name of the repository.
// repositoryID: Numeric ID of the repository.
// sso: The IAM Identity Center configuration.
func TrustPolicy(identityProviderArn, owner, ownerID, repository string,
	repositoryID int,
	sso *awsConf.SSO,
) map[string]any {
	return trustPolicy(identityProviderArn, owner, ownerID, repository, repositoryID, sso)
}

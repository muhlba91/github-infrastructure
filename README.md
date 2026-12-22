# GitHub Infrastructure

[![Build status](https://img.shields.io/github/actions/workflow/status/muhlba91/github-infrastructure/pipeline.yml?style=for-the-badge)](https://github.com/muhlba91/github-infrastructure/actions/workflows/pipeline.yml)
[![License](https://img.shields.io/github/license/muhlba91/github-infrastructure?style=for-the-badge)](LICENSE.md)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/muhlba91/github-infrastructure/badge?style=for-the-badge)](https://scorecard.dev/viewer/?uri=github.com/muhlba91/github-infrastructure)

This repository contains the automation for [GitHub Repositories](https://github.com) with optional Cloud Access using [Pulumi](http://pulumi.com).

---

## Requirements

- Tools from [mise](https://mise.jdx.dev): Go, golangci-lint, Pulumi and fnox, see [Development](#development)

## Creating the Infrastructure

To create the services, a [Pulumi Stack](https://www.pulumi.com/docs/concepts/stack/) with the correct configuration needs to exists.

The stack can be deployed via:

```bash
pulumi up
```

## Destroying the Infrastructure

The entire infrastructure can be destroyed via:

```bash
pulumi destroy
```

**Attention**: you must set `ALLOW_REPOSITORY_DELETION="true"` as an environment variable to be able to delete repositories!

## Secrets

This is a bootstrap repository: it creates the repositories, Vault's mounts and the CI identities, so its inputs never
come from Vault. The secrets are read with [fnox](https://fnox.jdx.dev) from Google Secret Manager (see
[`fnox.toml`](fnox.toml)):

- **CI:** Google credentials from workload identity (managed by this repository itself); a step loads the secrets into
  the job's environment.

- **Locally:** with your Application Default Credentials (`gcloud auth application-default login`) and, for AWS, your IAM Identity Center login (`aws sso login --profile ci-assume`):

  ```bash
  fnox exec -- pulumi preview --stack prod
  ```

  Local overrides go into `fnox.local.toml` (gitignored).

The initial bootstrap (what must exist before the first deployment, and how to seed the secrets) is described in
[BOOTSTRAP.md](BOOTSTRAP.md).

## Environment Variables

To successfully run, and configure the Pulumi plugins, you need to set a list of environment variables (fnox sets them, see [Secrets](#secrets)). Alternatively, refer to the used Pulumi provider's configuration documentation.

- `ALLOW_REPOSITORY_DELETION`: set to `true` to allow repository deletion
- `IGNORE_UNMANAGED_REPOSITORIES`: set to `true` to skip the import check of `manageLifecycle: false` repositories, needed for one run after importing such a repository
- `AWS_REGION`: the AWS region to use
- `AWS_IDENTITY_ROLE_ARN`: the ARN of this repository's AWS CI role; CI assumes it by OIDC, the `aws` lease in `fnox.toml` assumes it locally and provides `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` and `AWS_SESSION_TOKEN`
- `CLOUDSDK_COMPUTE_REGION`: the Google Cloud (GCP) region
- `CLOUDSDK_CORE_PROJECT`: the Google Cloud (GCP) default project
- `SCW_ACCESS_KEY`: the Scaleway access key
- `SCW_SECRET_KEY`: the Scaleway secret key
- `SCW_ORGANIZATION_ID`: the Scaleway organization ID
- `SCW_PROJECT_ID`: the Scaleway project ID
- `SCW_DEFAULT_REGION`: the Scaleway default region
- `SCW_DEFAULT_ZONE`: the Scaleway default zone
- `GITHUB_TOKEN`: the GitHub token with permissions to manage repositories
- `GITLAB_TOKEN`: the GitLab token with permissions to manage access
- `OAUTH_CLIENT_ID`: Tailscale OAuth client ID
- `OAUTH_CLIENT_SECRET`: Tailscale OAuth client secret

---

## Configuration

The following section describes the configuration which must be set in the Pulumi Stack.

***Attention:*** do use [Secrets Encryption](https://www.pulumi.com/docs/concepts/secrets/#:~:text=Pulumi%20never%20sends%20authentication%20secrets,“secrets”%20for%20extra%20protection.) provided by Pulumi for secret values!

### AWS

AWS configuration is based on each allowed account.

```yaml
aws:
  defaultRegion: the default region for every account
  account: a map of AWS accounts to IAM role configuration
    <ACCOUNT_ID>:
      roleArn: the IAM role ARN to assume with correct permissions
      externalId: the the ExternalID property to assume the role
      oidc: optional, the IAM OpenID Connect providers of the account
        github: create the GitHub Actions identity provider, required if a repository references the account (optional, default: false)
        gitlab: create the GitLab CI identity provider, required for GitLab CI jobs which assume a role in the account (optional, default: false)
  sso: optional, the IAM Identity Center permission set the CI roles trust for local runs
    organizationId: the ID of the AWS Organization (required for the trust to be created)
    permissionSetName: the name of the permission set, defaults to ci-assume
```

> [!WARNING]
> Disabling an `oidc` flag deletes the provider and breaks every role which trusts it, including roles of other repositories.
> Check the account's role trust policies first.

### Google Cloud

Google Cloud configuration is based on each allowed project.

```yaml
google:
  allowHmacKeys: allows creating HMAC Google Cloud Storage keys
  defaultRegion: the default region for every project
  projects: a map containing all allowed project identifiers
    <PROJECT_ID>: the configuration of the project, {} for none
      oidc: optional, the Workload Identity Pools of the project
        github: create the pool and provider for GitHub Actions, required for the default project of a repository (optional, default: false)
```

> [!WARNING]
> Disabling `oidc.github` or removing the project deletes the project's pool and provider, and everything which authenticates through them fails.
> Check the pool's users first.

### Repositories

Repositories configuration sets default values and GitHub account information.

```yaml
repositories:
  owner: the owner/organization of all repositories
  subscription: the subscription type of the user/organization (e.g. "none")
```

### Scaleway

Scaleway configuration is based on each allowed project.

```yaml
scaleway:
  defaultRegion: the default region for every project
  defaultZone: the default zone for every project
  organizationID: the Scaleway organization ID
  projects: a map containing all allowed project identifiers
```

### Vault

Vault connection configuration. The token will be retrieved from the corresponding stack's output.

With `enabled: true` the run fails if the core infrastructure stack has no root token.

> [!WARNING]
> `enabled: false` deletes the Vault mounts, including every secret in them, and the CI roles.
> Keep `enabled: true` unless they are meant to be deleted.

```yaml
vault:
  address: the URL to the Vault instance
  enabled: whether Vault integration is enabled
```

#### Repository YAML

Repositories are defined in YAML format. For each repository to create a YAML file must be created in [assets/repositories/](assets/repositories/). The file must be named `<name>.yml`, after the repository. The run fails on unknown keys, keys or list items without a value, float values, a second YAML document, a `name` which differs from the file name, files other than `.yml` (except hidden ones) and an empty directory.

The format is described in the [template](assets/templates/repository.yml).

---

## Continuous Integration and Automations

- [GitHub Actions](https://docs.github.com/en/actions) are linting, and verifying the code.
- [Renovate Bot](https://github.com/renovatebot/renovate) is updating Go modules, and GitHub Actions.

## Development

Tool versions (Go, golangci-lint, Pulumi) are managed with [mise](https://mise.jdx.dev): run `mise trust` and `mise install` once, then use the usual commands (`make lint`, `make test`, `go test ./...`).

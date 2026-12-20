package aws_test

import (
	"testing"

	"github.com/muhlba91/github-infrastructure/pkg/lib/aws"
	awsConf "github.com/muhlba91/github-infrastructure/pkg/model/config/aws"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

func TestValidateIdentityProviders(t *testing.T) {
	enabled := true
	account := "111111111111"
	region := "eu-west-1"
	repositories := []*repoConf.Config{{
		Name: "repo",
		AccessPermissions: &repoConf.AccessPermissionsConfig{
			Aws: &repoConf.AwsAccessConfig{Account: &account},
		},
	}}

	tests := map[string]struct {
		configured string
		oidc       *awsConf.OIDC
		wantErr    bool
	}{
		"unset":        {account, nil, true},
		"gitlab":       {account, &awsConf.OIDC{GitLab: &enabled}, true},
		"enabled":      {account, &awsConf.OIDC{GitHub: &enabled}, false},
		"unconfigured": {"222222222222", &awsConf.OIDC{GitHub: &enabled}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := aws.ValidateIdentityProviders(repositories, &awsConf.Config{
				DefaultRegion: &region,
				Account:       map[string]*awsConf.Account{test.configured: {OIDC: test.oidc}},
			})
			if (err != nil) != test.wantErr {
				t.Errorf("error = %v, want error %v", err, test.wantErr)
			}
		})
	}
}

func TestValidateIdentityProviders_NoAccount(t *testing.T) {
	repositories := []*repoConf.Config{{
		Name:              "repo",
		AccessPermissions: &repoConf.AccessPermissionsConfig{Aws: &repoConf.AwsAccessConfig{}},
	}}

	if err := aws.ValidateIdentityProviders(repositories, &awsConf.Config{}); err == nil {
		t.Error("error = nil, want an error for the missing account")
	}
}

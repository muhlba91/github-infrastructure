package google_test

import (
	"testing"

	"github.com/muhlba91/github-infrastructure/pkg/lib/google"
	googleConf "github.com/muhlba91/github-infrastructure/pkg/model/config/google"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

func TestValidateProjects(t *testing.T) {
	config := &googleConf.Config{
		Projects: map[string]*googleConf.Project{
			"pool":    {OIDC: &googleConf.OIDC{GitHub: new(true)}},
			"no-pool": {},
		},
	}
	main, noPool, unknown := "pool", "no-pool", "unknown"

	tests := map[string]struct {
		access  repoConf.GoogleAccessConfig
		wantErr bool
	}{
		"enabled":      {repoConf.GoogleAccessConfig{Project: &main}, false},
		"no project":   {repoConf.GoogleAccessConfig{}, true},
		"no pool":      {repoConf.GoogleAccessConfig{Project: &noPool}, true},
		"unconfigured": {repoConf.GoogleAccessConfig{Project: &unknown}, true},
		"linked": {repoConf.GoogleAccessConfig{
			Project:        &main,
			LinkedProjects: map[string]repoConf.GoogleLinkedAccessConfig{noPool: {}},
		}, false},
		"linked unconfigured": {repoConf.GoogleAccessConfig{
			Project:        &main,
			LinkedProjects: map[string]repoConf.GoogleLinkedAccessConfig{unknown: {}},
		}, true},
		"role unconfigured": {repoConf.GoogleAccessConfig{
			Project: &main,
			ServiceAccounts: map[string]repoConf.GoogleServiceAccountConfig{
				"account": {Roles: map[string][]string{unknown: {"roles/viewer"}}},
			},
		}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := google.ValidateProjects([]*repoConf.Config{{
				Name:              "repo",
				AccessPermissions: &repoConf.AccessPermissionsConfig{Google: &test.access},
			}}, config)
			if (err != nil) != test.wantErr {
				t.Errorf("error = %v, want error %v", err, test.wantErr)
			}
		})
	}
}

package scaleway_test

import (
	"testing"

	"github.com/muhlba91/github-infrastructure/pkg/lib/scaleway"
	repoConf "github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
	scalewayConf "github.com/muhlba91/github-infrastructure/pkg/model/config/scaleway"
)

func TestValidateProjects(t *testing.T) {
	id := "id"
	config := &scalewayConf.Config{Projects: map[string]*string{"configured": &id}}
	configured, unknown := "configured", "unknown"

	tests := map[string]struct {
		access  repoConf.ScalewayAccessConfig
		wantErr bool
	}{
		"configured":   {repoConf.ScalewayAccessConfig{Project: &configured}, false},
		"no project":   {repoConf.ScalewayAccessConfig{}, true},
		"unconfigured": {repoConf.ScalewayAccessConfig{Project: &unknown}, true},
		"linked unconfigured": {repoConf.ScalewayAccessConfig{
			Project:        &configured,
			LinkedProjects: map[string]repoConf.ScalewayLinkedAccessConfig{unknown: {}},
		}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := scaleway.ValidateProjects([]*repoConf.Config{{
				Name:              "repo",
				AccessPermissions: &repoConf.AccessPermissionsConfig{Scaleway: &test.access},
			}}, config)
			if (err != nil) != test.wantErr {
				t.Errorf("error = %v, want error %v", err, test.wantErr)
			}
		})
	}
}

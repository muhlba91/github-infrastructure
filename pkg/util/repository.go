package util

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"

	"github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

// ParseRepositoriesFromFiles reads the repository configuration files from the specified directory.
// Mistakes which would silently drop settings, and so delete their resources, fail.
// dir: The directory with the repository configuration files.
func ParseRepositoriesFromFiles(dir string) ([]*repository.Config, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Err(err).Msgf("[repository] error reading repository configuration directory: %s", dir)
		return nil, err
	}

	var repos []*repository.Config
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		b, rErr := os.ReadFile(full)
		if rErr != nil {
			log.Err(rErr).Msgf("[repository] error reading repository configuration file: %s", full)
			return nil, rErr
		}

		r, pErr := parseRepository(b)
		if pErr != nil {
			log.Err(pErr).Msgf("[repository] error parsing repository configuration file: %s", full)
			return nil, pErr
		}
		repos = append(repos, r)
	}

	return repos, nil
}

// parseRepository decodes a repository configuration. It fails on unknown keys, keys without a value, further YAML
// documents and a missing name.
// b: The content of the repository configuration file.
func parseRepository(b []byte) (*repository.Config, error) {
	var r repository.Config
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if err := decoder.Decode(&r); err != nil {
		return nil, err
	}
	if dErr := decoder.Decode(&yaml.Node{}); !errors.Is(dErr, io.EOF) {
		return nil, errors.New("more than one YAML document")
	}

	var document yaml.Node
	if yErr := yaml.Unmarshal(b, &document); yErr != nil {
		return nil, yErr
	}
	if key := emptyKey(&document); key != "" {
		return nil, fmt.Errorf("key %q has no value", key)
	}

	if r.Name == "" {
		return nil, errors.New("the repository has no name")
	}

	return &r, nil
}

// emptyKey returns the first key without a value, or an empty string.
// node: The YAML node to search.
func emptyKey(node *yaml.Node) string {
	for i, child := range node.Content {
		if node.Kind == yaml.MappingNode && i%2 == 1 && child.ShortTag() == "!!null" {
			return node.Content[i-1].Value
		}
		if key := emptyKey(child); key != "" {
			return key
		}
	}
	return ""
}

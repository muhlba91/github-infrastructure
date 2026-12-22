package util

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"

	"github.com/muhlba91/github-infrastructure/pkg/model/config/repository"
)

// repositoryExtension is the file extension of the repository configuration files.
const repositoryExtension = ".yml"

// ParseRepositoriesFromFiles reads the repository configuration files from the specified directory.
// Mistakes which would silently drop repositories or settings, and so delete their resources, fail.
// Hidden files are skipped, unless they end in .yml (e.g. .github.yml).
// dir: The directory with the repository configuration files.
func ParseRepositoriesFromFiles(dir string) ([]*repository.Config, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Err(err).Msgf("[repository] error reading repository configuration directory: %s", dir)
		return nil, err
	}

	var repos []*repository.Config
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") && !strings.HasSuffix(e.Name(), repositoryExtension) {
			continue
		}

		full := filepath.Join(dir, e.Name())
		r, pErr := parseRepositoryFile(full)
		if pErr != nil {
			log.Err(pErr).Msgf("[repository] error loading repository configuration file: %s", full)
			return nil, pErr
		}
		repos = append(repos, r)
	}

	if len(repos) == 0 {
		eErr := fmt.Errorf("no repository configuration files in %q", dir)
		log.Err(eErr).Msg("[repository] error reading repository configurations")
		return nil, eErr
	}

	return repos, nil
}

// parseRepositoryFile decodes a repository configuration file. It fails on unknown keys, keys or list items without a
// value, float values, further YAML documents and a name which does not match the file name.
// path: The path of the file.
func parseRepositoryFile(path string) (*repository.Config, error) {
	name, ok := strings.CutSuffix(filepath.Base(path), repositoryExtension)
	if !ok {
		return nil, fmt.Errorf("file name must end in %q", repositoryExtension)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var r repository.Config
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if dErr := decoder.Decode(&r); dErr != nil {
		return nil, dErr
	}
	if mErr := decoder.Decode(&yaml.Node{}); !errors.Is(mErr, io.EOF) {
		return nil, errors.New("more than one YAML document")
	}

	var document yaml.Node
	if yErr := yaml.Unmarshal(b, &document); yErr != nil {
		return nil, yErr
	}
	if line := invalidLine(&document); line != 0 {
		return nil, fmt.Errorf("line %d: missing or float value", line)
	}

	if r.Name == "" || r.Name != name {
		return nil, fmt.Errorf("repository name %q does not match the file name %q", r.Name, name)
	}

	return &r, nil
}

// invalidLine returns the line of the first key or list item without a value, or with a float value, or 0.
// The decoder would drop the former, and truncate the latter in integer fields.
// node: The YAML node to search.
func invalidLine(node *yaml.Node) int {
	for _, child := range node.Content {
		if child.ShortTag() == "!!null" || child.ShortTag() == "!!float" {
			return child.Line
		}
		if line := invalidLine(child); line != 0 {
			return line
		}
	}
	return 0
}

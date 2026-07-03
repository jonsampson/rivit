package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/jonsampson/rivit/internal/domain"
	"gopkg.in/yaml.v3"
)

type configFile struct {
	Version    int                  `yaml:"version"`
	Workspaces map[string]workspace `yaml:"workspaces"`
	Secrets    secretsConfig        `yaml:"secrets"`
}

type workspace struct {
	Path  string       `yaml:"path"`
	Repos []repository `yaml:"repos"`
}

type repository struct {
	URL    string  `yaml:"url"`
	Secret *secret `yaml:"secret,omitempty"`
}

type secret struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
}

type secretsConfig struct {
	Provider string `yaml:"provider"`
	Path     string `yaml:"path"`
}

type change struct {
	Workspace string
	URL       string
	OldSource string
	NewSource string
	Moved     bool
}

func main() {
	configPath := flag.String("config", "", "path to rivit config.yaml")
	write := flag.Bool("write", false, "write migrated config")
	moveSecrets := flag.Bool("move-secrets", false, "move existing secret files from old source paths to new source paths")
	flag.Parse()
	if flag.NFlag() == 0 && flag.NArg() == 0 {
		flag.Usage()
		return
	}

	path := *configPath
	if path == "" {
		defaultPath, err := defaultConfigPath()
		if err != nil {
			exitf("resolve default config path: %v", err)
		}
		path = defaultPath
	}

	cfg, err := loadConfig(path)
	if err != nil {
		exitf("load config: %v", err)
	}

	changes, err := migrate(&cfg, *write && *moveSecrets)
	if err != nil {
		exitf("migrate config: %v", err)
	}

	if len(changes) == 0 {
		fmt.Println("no changes needed")
		return
	}

	for _, c := range changes {
		fmt.Printf("%s: %s\n  %s -> %s\n", c.Workspace, c.URL, c.OldSource, c.NewSource)
		if c.Moved {
			fmt.Println("  moved secret file")
		}
	}

	if !*write {
		fmt.Printf("dry-run: %d change(s); rerun with --write to update config\n", len(changes))
		return
	}

	if err := saveConfig(path, cfg); err != nil {
		exitf("save config: %v", err)
	}
	fmt.Printf("updated %s with %d change(s)\n", path, len(changes))
}

func migrate(cfg *configFile, moveSecrets bool) ([]change, error) {
	changes := []change{}
	workspaceNames := make([]string, 0, len(cfg.Workspaces))
	for name := range cfg.Workspaces {
		workspaceNames = append(workspaceNames, name)
	}
	sort.Strings(workspaceNames)

	for _, workspaceName := range workspaceNames {
		ws := cfg.Workspaces[workspaceName]
		for i := range ws.Repos {
			repo := &ws.Repos[i]
			if repo.Secret == nil {
				continue
			}
			newSource, err := domain.SecretSourceFromRemoteURL(repo.URL, repo.Secret.Target)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", workspaceName, repo.URL, err)
			}
			if repo.Secret.Source == newSource {
				continue
			}

			c := change{Workspace: workspaceName, URL: repo.URL, OldSource: repo.Secret.Source, NewSource: newSource}
			if moveSecrets {
				moved, err := moveSecretFile(cfg.Secrets.Path, repo.Secret.Source, newSource)
				if err != nil {
					return nil, err
				}
				c.Moved = moved
			}
			repo.Secret.Source = newSource
			changes = append(changes, c)
		}
		cfg.Workspaces[workspaceName] = ws
	}
	return changes, nil
}

func moveSecretFile(root string, oldSource string, newSource string) (bool, error) {
	if root == "" {
		return false, errors.New("secrets.path is required to move secret files")
	}
	oldPath := filepath.Join(root, oldSource)
	newPath := filepath.Join(root, newSource)

	if _, err := os.Stat(oldPath); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("stat old secret %s: %w", oldPath, err)
	}

	if _, err := os.Stat(newPath); err == nil {
		return false, fmt.Errorf("new secret already exists: %s", newPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("stat new secret %s: %w", newPath, err)
	}

	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return false, fmt.Errorf("create new secret directory: %w", err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return false, fmt.Errorf("move secret %s to %s: %w", oldPath, newPath, err)
	}
	return true, nil
}

func loadConfig(path string) (configFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return configFile{}, err
	}
	var cfg configFile
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return configFile{}, err
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	return cfg, nil
}

func saveConfig(path string, cfg configFile) error {
	data, err := marshalConfigYAML(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func marshalConfigYAML(cfg configFile) ([]byte, error) {
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) > 0 {
		quoteAndSortMapField(doc.Content[0], "workspaces")
	}

	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func quoteAndSortMapField(root *yaml.Node, field string) {
	if root == nil || root.Kind != yaml.MappingNode {
		return
	}

	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		value := root.Content[i+1]
		if key.Value != field || value.Kind != yaml.MappingNode {
			continue
		}
		sortMappingNode(value)
		for j := 0; j+1 < len(value.Content); j += 2 {
			value.Content[j].Style = yaml.DoubleQuotedStyle
		}
		return
	}
}

func sortMappingNode(node *yaml.Node) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}

	type pair struct {
		key   *yaml.Node
		value *yaml.Node
	}
	pairs := make([]pair, 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		pairs = append(pairs, pair{key: node.Content[i], value: node.Content[i+1]})
	}
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].key.Value < pairs[j].key.Value
	})
	node.Content = node.Content[:0]
	for _, p := range pairs {
		node.Content = append(node.Content, p.key, p.value)
	}
}

func defaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rivit", "config.yaml"), nil
}

func exitf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(2)
}

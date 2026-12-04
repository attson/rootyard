package projectenv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type Store struct {
	paths           Paths
	targetPaths     TargetPaths
	systemAuthority installedSystemAuthority
	initErr         error
	idGenerator     func(string) (string, error)
	now             func() time.Time
	writeFile       func(string, []byte, os.FileMode) error
}

func NewStore(configPath string, targetPaths ...TargetPaths) *Store {
	roots, err := defaultTargetPaths()
	authority := installedSystemAuthority{}
	if len(targetPaths) > 0 {
		roots = targetPaths[0]
		// Explicit in-process constructor injection is the only source of this
		// capability. Neither later path changes nor persisted targets inherit it.
		authority.simulatedRoot = roots.SystemSkills
	}
	return &Store{
		paths:           PathsForConfig(configPath),
		targetPaths:     roots,
		systemAuthority: authority,
		initErr:         err,
		idGenerator:     generateOpaqueID,
		now:             time.Now,
		writeFile:       atomicWriteFile,
	}
}

func (s *Store) Load(ctx context.Context) (Document, error) {
	if err := ctx.Err(); err != nil {
		return Document{}, err
	}
	var document Document
	err := withFileLock(ctx, s.paths.ConfigLock, func() error {
		var err error
		document, err = s.loadUnlocked()
		return err
	})
	return document, err
}

func (s *Store) Update(ctx context.Context, expectedRevision string, mutate func(*Config) error) (Document, error) {
	var updated Document
	err := withFileLock(ctx, s.paths.ConfigLock, func() error {
		current, err := s.loadUnlocked()
		if err != nil {
			return err
		}
		if expectedRevision != current.Revision {
			return newError(ErrEnvironmentStale, "project environment configuration changed", "reload and retry")
		}
		next := current.Config
		if err := mutate(&next); err != nil {
			return err
		}
		normalizeConfigCollections(&next)
		if err := ValidateConfig(next); err != nil {
			return err
		}
		data, err := marshalConfig(next)
		if err != nil {
			return err
		}
		if err := s.writeFile(s.paths.Config, data, 0o600); err != nil {
			return &Error{Code: ErrInvalidEnvironment, Message: "write project environment configuration", Detail: err.Error(), Cause: err}
		}
		updated = Document{Config: next, Revision: revisionFor(data)}
		return nil
	})
	return updated, err
}

func (s *Store) loadUnlocked() (Document, error) {
	if s.initErr != nil {
		return Document{}, s.initErr
	}
	data, err := os.ReadFile(s.paths.Config)
	if errors.Is(err, os.ErrNotExist) {
		cfg := emptyConfig()
		cfg.Targets = []ManagedTarget{
			builtInUserTarget(s.targetPaths.UserSkills, time.Unix(0, 0).UTC()),
			builtInSystemTarget(s.targetPaths.SystemSkills, time.Unix(0, 0).UTC()),
		}
		if err := ValidateConfig(cfg); err != nil {
			return Document{}, err
		}
		canonical, marshalErr := marshalConfig(cfg)
		if marshalErr != nil {
			return Document{}, marshalErr
		}
		return Document{Config: cfg, Revision: revisionFor(append([]byte("absent\x00"), canonical...))}, nil
	}
	if err != nil {
		return Document{}, &Error{Code: ErrInvalidEnvironment, Message: "read project environment configuration", Detail: err.Error(), Cause: err}
	}
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Document{}, &Error{Code: ErrInvalidEnvironment, Message: "parse project environment configuration", Detail: err.Error(), Cause: err}
	}
	if header.Version == 1 || header.Version == 2 {
		cfg, err := migrateToV3(data, header.Version, s.idGenerator, s.now(), s.targetPaths)
		if err != nil {
			return Document{}, &Error{Code: ErrInvalidEnvironment, Message: "migrate project environment configuration", Detail: err.Error(), Cause: err}
		}
		canonical, err := marshalConfig(cfg)
		if err != nil {
			return Document{}, err
		}
		if err := s.writeFile(s.paths.Config, canonical, 0o600); err != nil {
			return Document{}, &Error{Code: ErrInvalidEnvironment, Message: "write migrated project environment configuration", Detail: err.Error(), Cause: err}
		}
		return Document{Config: cfg, Revision: revisionFor(canonical)}, nil
	}
	if header.Version != CurrentConfigVersion {
		return Document{}, newError(ErrUnsupportedVersion, "unsupported project environment version", fmt.Sprintf("version %d", header.Version))
	}
	var cfg Config
	if err := decodeStrictJSON(data, &cfg); err != nil {
		return Document{}, &Error{Code: ErrInvalidEnvironment, Message: "parse project environment configuration", Detail: err.Error(), Cause: err}
	}
	if err := migrateLaunchEnvPresets(&cfg); err != nil {
		return Document{}, err
	}
	normalizeConfigCollections(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return Document{}, err
	}
	return Document{Config: cfg, Revision: revisionFor(data)}, nil
}

func emptyConfig() Config {
	cfg := Config{Version: CurrentConfigVersion}
	normalizeConfigCollections(&cfg)
	return cfg
}

func normalizeConfigCollections(cfg *Config) {
	if cfg.SkillDiscoveryPaths == nil {
		cfg.SkillDiscoveryPaths = []string{}
	}
	if cfg.Resources.Settings == nil {
		cfg.Resources.Settings = []PoolItem{}
	}
	if cfg.Resources.IgnoredSettings == nil {
		cfg.Resources.IgnoredSettings = []IgnoredPoolItem{}
	}
	if cfg.Resources.Skills == nil {
		cfg.Resources.Skills = []SkillResource{}
	}
	for i := range cfg.Resources.Skills {
		if cfg.Resources.Skills[i].Files == nil {
			cfg.Resources.Skills[i].Files = []string{}
		}
	}
	if cfg.Resources.SkillPackages == nil {
		cfg.Resources.SkillPackages = []SkillPackage{}
	}
	for i := range cfg.Resources.SkillPackages {
		if cfg.Resources.SkillPackages[i].Members == nil {
			cfg.Resources.SkillPackages[i].Members = []SkillPackageMember{}
		}
	}
	if cfg.Presets == nil {
		cfg.Presets = []Preset{}
	}
	for i := range cfg.Presets {
		if cfg.Presets[i].SkillIDs == nil {
			cfg.Presets[i].SkillIDs = []string{}
		}
	}
	if cfg.Rules == nil {
		cfg.Rules = []Rule{}
	}
	if cfg.Targets == nil {
		cfg.Targets = []ManagedTarget{}
	}
}

func marshalConfig(cfg Config) ([]byte, error) {
	normalizeConfigCollections(&cfg)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func decodeStrictJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON value")
		}
		return err
	}
	return nil
}

func revisionFor(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) (returnErr error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() {
		_ = temp.Close()
		if returnErr != nil {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(mode); err != nil {
		return err
	}
	if _, err := temp.Write(data); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	if err := syncDirectory(dir); err != nil {
		return err
	}
	return nil
}

func syncDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}

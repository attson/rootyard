package projectenv

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// LaunchEnvPreset reads the legacy standalone records. New writes use Preset.LaunchEnv.
type LaunchEnvPreset struct {
	ID   string            `json:"id"`
	Name string            `json:"name"`
	Env  map[string]string `json:"env"`
}

type SaveLaunchEnvPresetRequest struct {
	Revision string            `json:"revision"`
	ID       string            `json:"id,omitempty"`
	Name     string            `json:"name"`
	Env      map[string]string `json:"env"`
}

type DeleteLaunchEnvPresetRequest struct {
	Revision string `json:"revision"`
	ID       string `json:"id"`
}

var launchEnvVariableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validateLaunchEnvPresets(presets []LaunchEnvPreset) error {
	ids, names := map[string]bool{}, map[string]bool{}
	for _, preset := range presets {
		name := strings.TrimSpace(preset.Name)
		if strings.TrimSpace(preset.ID) == "" || name == "" || strings.ContainsAny(preset.Name, "\x00\r\n") {
			return newError(ErrInvalidEnvironment, "launch ENV preset ID and single-line name are required", preset.ID)
		}
		if ids[preset.ID] || names[name] {
			return newError(ErrInvalidEnvironment, "duplicate launch ENV preset ID or name", name)
		}
		ids[preset.ID], names[name] = true, true
		for key, value := range preset.Env {
			if !launchEnvVariableName.MatchString(key) {
				return newError(ErrInvalidEnvironment, "invalid launch ENV variable name", key)
			}
			if strings.ContainsAny(value, "\x00\r\n") {
				return newError(ErrInvalidEnvironment, "launch ENV values must be single-line and contain no NUL", key)
			}
		}
	}
	return nil
}

func (s *Service) SaveLaunchEnvPreset(ctx context.Context, request SaveLaunchEnvPresetRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		preset := Preset{ID: request.ID, Name: strings.TrimSpace(request.Name), LaunchEnv: cloneLaunchEnv(request.Env), SkillIDs: []string{}}
		if preset.LaunchEnv == nil {
			preset.LaunchEnv = map[string]string{}
		}
		// Validate the untrimmed name as well so newlines cannot disappear during normalization.
		if strings.ContainsAny(request.Name, "\x00\r\n") {
			return newError(ErrInvalidEnvironment, "launch ENV preset name must be single-line", request.ID)
		}
		for _, existing := range cfg.Presets {
			if existing.ID != request.ID && strings.TrimSpace(existing.Name) == preset.Name {
				return newError(ErrInvalidEnvironment, "duplicate preset name", preset.Name)
			}
		}
		if request.ID == "" {
			id, err := s.idGenerator("preset_")
			if err != nil {
				return err
			}
			preset.ID = id
			cfg.Presets = append(cfg.Presets, preset)
			return nil
		}
		for i := range cfg.Presets {
			if cfg.Presets[i].ID == request.ID {
				cfg.Presets[i].Name = preset.Name
				cfg.Presets[i].LaunchEnv = preset.LaunchEnv
				return nil
			}
		}
		return newError(ErrPresetNotFound, "launch ENV preset not found", request.ID)
	})
}

func (s *Service) DeleteLaunchEnvPreset(ctx context.Context, request DeleteLaunchEnvPresetRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		for i, preset := range cfg.Presets {
			if preset.ID == request.ID && preset.LaunchEnv != nil {
				cfg.Presets[i].LaunchEnv = nil
				return nil
			}
		}
		return newError(ErrPresetNotFound, "launch ENV preset not found", request.ID)
	})
}

func cloneLaunchEnv(env map[string]string) map[string]string {
	if env == nil {
		return nil
	}
	clone := make(map[string]string, len(env))
	for key, value := range env {
		clone[key] = value
	}
	return clone
}

// Normalize legacy records in memory only. The raw document revision remains
// authoritative until an explicit revision-checked mutation persists the result.
func migrateLaunchEnvPresets(cfg *Config) error {
	if err := validateLaunchEnvPresets(cfg.LaunchEnvPresets); err != nil {
		return err
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for _, preset := range cfg.Presets {
		ids[preset.ID], names[strings.TrimSpace(preset.Name)] = true, true
	}
	for _, legacy := range cfg.LaunchEnvPresets {
		id, name := legacy.ID, strings.TrimSpace(legacy.Name)
		for n := 1; ids[id]; n++ {
			id = fmt.Sprintf("%s_env_%d", legacy.ID, n)
		}
		for n := 1; names[name]; n++ {
			name = fmt.Sprintf("%s (ENV %d)", strings.TrimSpace(legacy.Name), n)
		}
		env := cloneLaunchEnv(legacy.Env)
		if env == nil {
			env = map[string]string{}
		}
		cfg.Presets = append(cfg.Presets, Preset{ID: id, Name: name, LaunchEnv: env, SkillIDs: []string{}})
		ids[id], names[name] = true, true
	}
	cfg.LaunchEnvPresets = nil
	return nil
}

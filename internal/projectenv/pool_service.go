package projectenv

import (
	"context"
	"time"
)

type SavePoolItemRequest struct {
	Revision    string       `json:"revision"`
	ID          string       `json:"id,omitempty"`
	Adapter     *AdapterName `json:"adapter,omitempty"`
	Field       *string      `json:"field,omitempty"`
	Value       *string      `json:"value,omitempty"`
	Name        *string      `json:"name,omitempty"`
	Description *string      `json:"description,omitempty"`
}

type ReplacePoolItemRequest struct {
	Revision     string      `json:"revision"`
	ID           string      `json:"id"`
	Adapter      AdapterName `json:"adapter"`
	Field        string      `json:"field"`
	Value        string      `json:"value"`
	Name         string      `json:"name,omitempty"`
	Description  string      `json:"description,omitempty"`
	PresetIDs    []string    `json:"presetIds"`
	DeleteSource bool        `json:"deleteSource"`
}

type DeletePoolItemRequest struct {
	Revision string `json:"revision"`
	ID       string `json:"id"`
}

type IgnorePoolItemRequest struct {
	Revision string `json:"revision"`
	ID       string `json:"id"`
}

type RestoreIgnoredPoolItemRequest struct {
	Revision    string         `json:"revision"`
	Adapter     AdapterName    `json:"adapter"`
	Field       string         `json:"field"`
	Value       string         `json:"value"`
	Source      ResourceSource `json:"source,omitempty"`
	Name        string         `json:"name,omitempty"`
	Description string         `json:"description,omitempty"`
}

func (s *Service) SavePoolItem(ctx context.Context, request SavePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		if request.ID != "" {
			index := findPoolItemIndex(cfg.Resources.Settings, request.ID)
			if index < 0 {
				return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
			}
			current := cfg.Resources.Settings[index]
			next := current
			if request.Adapter != nil {
				next.Adapter = *request.Adapter
			}
			if request.Field != nil {
				next.Field = *request.Field
			}
			if request.Value != nil {
				next.Value = *request.Value
			}
			if request.Name != nil {
				next.Name = *request.Name
			}
			if request.Description != nil {
				next.Description = *request.Description
			}
			value, err := canonicalToolPoolValue(next.Adapter, next.Field, next.Value, *cfg)
			if err != nil {
				return err
			}
			next.Value = value
			currentIdentity := poolItemIdentity(current, *cfg)
			nextIdentity := poolItemIdentity(next, *cfg)
			if nextIdentity != currentIdentity {
				if poolItemIsReferenced(*cfg, current.ID) {
					return newError(ErrPoolItemInUse, "configuration pool item is referenced by saved configuration", current.ID)
				}
				if duplicate := findPoolIdentity(cfg.Resources.Settings, nextIdentity); duplicate >= 0 && duplicate != index {
					return newError(ErrDuplicatePoolItem, "configuration pool item already exists", cfg.Resources.Settings[duplicate].ID)
				}
				cfg.Resources.IgnoredSettings = removeIgnoredIdentity(cfg.Resources.IgnoredSettings, nextIdentity)
			}
			next.UpdatedAt = s.now().UTC().Format(time.RFC3339Nano)
			cfg.Resources.Settings[index] = next
			return nil
		}

		if request.Adapter == nil || request.Field == nil || request.Value == nil {
			return newError(ErrInvalidEnvironment, "pool item adapter, field, and value are required", "")
		}
		value, err := canonicalToolPoolValue(*request.Adapter, *request.Field, *request.Value, *cfg)
		if err != nil {
			return err
		}
		id, err := s.idGenerator("pool_")
		if err != nil {
			return err
		}
		source := ResourceSource{Kind: ResourceSourceManual, ID: id, Label: "Manual"}
		identity := poolIdentity(*request.Adapter, *request.Field, value, *cfg)
		if index := findPoolIdentity(cfg.Resources.Settings, identity); index >= 0 {
			return newError(ErrDuplicatePoolItem, "configuration pool item already exists", cfg.Resources.Settings[index].ID)
		}
		cfg.Resources.IgnoredSettings = removeIgnoredIdentity(cfg.Resources.IgnoredSettings, identity)
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		item := PoolItem{
			ID: id, Adapter: *request.Adapter, Field: *request.Field, Value: value,
			Source:    source,
			CreatedAt: timestamp, UpdatedAt: timestamp,
		}
		if request.Name != nil {
			item.Name = *request.Name
		}
		if request.Description != nil {
			item.Description = *request.Description
		}
		cfg.Resources.Settings = append(cfg.Resources.Settings, item)
		return nil
	})
}

func (s *Service) DeletePoolItem(ctx context.Context, request DeletePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		index := findPoolItemIndex(cfg.Resources.Settings, request.ID)
		if index < 0 {
			return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
		}
		if poolItemIsReferenced(*cfg, request.ID) {
			return newError(ErrPoolItemInUse, "configuration pool item is referenced by saved configuration", request.ID)
		}
		cfg.Resources.Settings = append(cfg.Resources.Settings[:index], cfg.Resources.Settings[index+1:]...)
		return nil
	})
}

func (s *Service) IgnorePoolItem(ctx context.Context, request IgnorePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		index := findPoolItemIndex(cfg.Resources.Settings, request.ID)
		if index < 0 {
			return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
		}
		item := cfg.Resources.Settings[index]
		if poolItemIsReferenced(*cfg, item.ID) {
			return newError(ErrPoolItemInUse, "configuration pool item is referenced by saved configuration", item.ID)
		}
		cfg.Resources.Settings = append(cfg.Resources.Settings[:index], cfg.Resources.Settings[index+1:]...)
		cfg.Resources.IgnoredSettings = append(cfg.Resources.IgnoredSettings, IgnoredPoolItem{
			Adapter: item.Adapter, Field: item.Field, Value: item.Value,
			Source:    item.Source,
			IgnoredAt: s.now().UTC().Format(time.RFC3339Nano),
		})
		return nil
	})
}

func (s *Service) RestoreIgnoredPoolItem(ctx context.Context, request RestoreIgnoredPoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		value, err := canonicalToolPoolValue(request.Adapter, request.Field, request.Value, *cfg)
		if err != nil {
			return err
		}
		request.Value = value
		identity := poolIdentity(request.Adapter, request.Field, request.Value, *cfg)
		index := findIgnoredIdentity(cfg.Resources.IgnoredSettings, identity)
		if index < 0 {
			return newError(ErrIgnoredPoolItemNotFound, "ignored configuration pool item not found", request.Field)
		}
		if active := findPoolIdentity(cfg.Resources.Settings, identity); active >= 0 {
			return newError(ErrDuplicatePoolItem, "configuration pool item already exists", cfg.Resources.Settings[active].ID)
		}
		id, err := s.idGenerator("pool_")
		if err != nil {
			return err
		}
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		cfg.Resources.Settings = append(cfg.Resources.Settings, PoolItem{
			ID: id, Adapter: request.Adapter, Field: request.Field, Value: request.Value,
			Source: request.Source,
			Name:   request.Name, Description: request.Description,
			CreatedAt: timestamp, UpdatedAt: timestamp,
		})
		cfg.Resources.IgnoredSettings = append(cfg.Resources.IgnoredSettings[:index], cfg.Resources.IgnoredSettings[index+1:]...)
		return nil
	})
}

func (s *Service) ReplacePoolItem(ctx context.Context, request ReplacePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		sourceIndex := findPoolItemIndex(cfg.Resources.Settings, request.ID)
		if sourceIndex < 0 {
			return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
		}
		value, err := canonicalToolPoolValue(request.Adapter, request.Field, request.Value, *cfg)
		if err != nil {
			return err
		}
		request.Value = value
		source := cfg.Resources.Settings[sourceIndex]
		if request.Adapter == source.Adapter && request.Field == source.Field && request.Value == source.Value {
			return newError(ErrDuplicatePoolItem, "replacement must use a different pool identity", source.ID)
		}

		references := poolReferencePresetIDs(*cfg, source.ID)
		selected := make(map[string]struct{}, len(request.PresetIDs))
		for _, id := range request.PresetIDs {
			if _, duplicate := selected[id]; duplicate {
				return newError(ErrInvalidEnvironment, "duplicate preset migration ID", id)
			}
			if _, referenced := references[id]; !referenced {
				return newError(ErrPoolReferenceMismatch, "preset does not reference source pool item", id)
			}
			selected[id] = struct{}{}
		}
		if request.DeleteSource && (len(selected) != len(references) || inlineToolsReferencePool(*cfg, source.ID)) {
			return newError(ErrPoolItemInUse, "source pool item still has references in saved configuration", source.ID)
		}

		targetIdentity := poolIdentity(request.Adapter, request.Field, request.Value, *cfg)
		targetIndex := findPoolIdentity(cfg.Resources.Settings, targetIdentity)
		var targetID string
		if targetIndex >= 0 {
			targetID = cfg.Resources.Settings[targetIndex].ID
		} else {
			id, err := s.idGenerator("pool_")
			if err != nil {
				return err
			}
			timestamp := s.now().UTC().Format(time.RFC3339Nano)
			targetID = id
			cfg.Resources.Settings = append(cfg.Resources.Settings, PoolItem{
				ID: id, Adapter: request.Adapter, Field: request.Field, Value: request.Value,
				Source: ResourceSource{Kind: ResourceSourceManual, ID: id, Label: "Manual"},
				Name:   request.Name, Description: request.Description,
				CreatedAt: timestamp, UpdatedAt: timestamp,
			})
		}
		for index := range cfg.Presets {
			if _, migrate := selected[cfg.Presets[index].ID]; !migrate {
				continue
			}
			rewritePoolReference(&cfg.Presets[index], source.ID, targetID)
		}
		if request.DeleteSource {
			sourceIndex = findPoolItemIndex(cfg.Resources.Settings, source.ID)
			cfg.Resources.Settings = append(cfg.Resources.Settings[:sourceIndex], cfg.Resources.Settings[sourceIndex+1:]...)
		}
		return nil
	})
}

func findPoolItemIndex(items []PoolItem, id string) int {
	for index := range items {
		if items[index].ID == id {
			return index
		}
	}
	return -1
}

func findPoolIdentity(items []PoolItem, identity string) int {
	for index, item := range items {
		if poolItemIdentity(item) == identity {
			return index
		}
	}
	return -1
}

func findIgnoredIdentity(items []IgnoredPoolItem, identity string) int {
	for index, item := range items {
		if ignoredPoolItemIdentity(item) == identity {
			return index
		}
	}
	return -1
}

func removeIgnoredIdentity(items []IgnoredPoolItem, identity string) []IgnoredPoolItem {
	index := findIgnoredIdentity(items, identity)
	if index < 0 {
		return items
	}
	return append(items[:index], items[index+1:]...)
}

func poolItemIsReferenced(cfg Config, id string) bool {
	return len(poolReferencePresetIDs(cfg, id)) > 0 || inlineToolsReferencePool(cfg, id)
}

func poolReferencePresetIDs(cfg Config, id string) map[string]struct{} {
	result := make(map[string]struct{})
	for _, preset := range cfg.Presets {
		if toolsReferencePool(preset.Tools, id) {
			result[preset.ID] = struct{}{}
		}
		for _, fields := range []FieldMap{preset.Git, preset.Codex} {
			for _, intent := range fields {
				if intent.PoolItemID == id {
					result[preset.ID] = struct{}{}
				}
			}
		}
	}
	return result
}

func rewritePoolReference(preset *Preset, sourceID, targetID string) {
	for tool, configuration := range preset.Tools {
		for field, id := range configuration.PoolItemIDs {
			if id == sourceID {
				configuration.PoolItemIDs[field] = targetID
			}
		}
		preset.Tools[tool] = configuration
	}

	for _, fields := range []FieldMap{preset.Git, preset.Codex} {
		for key, intent := range fields {
			if intent.PoolItemID != sourceID {
				continue
			}
			intent.PoolItemID = targetID
			fields[key] = intent
		}
	}
}

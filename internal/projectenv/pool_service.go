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
	Revision    string      `json:"revision"`
	Adapter     AdapterName `json:"adapter"`
	Field       string      `json:"field"`
	Value       string      `json:"value"`
	Name        string      `json:"name,omitempty"`
	Description string      `json:"description,omitempty"`
}

func (s *Service) SavePoolItem(ctx context.Context, request SavePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		if request.ID != "" {
			index := findPoolItemIndex(cfg.Pool.Items, request.ID)
			if index < 0 {
				return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
			}
			current := cfg.Pool.Items[index]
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
			if err := validatePoolValue(next.Adapter, next.Field, next.Value); err != nil {
				return err
			}
			currentIdentity := poolIdentity(current.Adapter, current.Field, current.Value)
			nextIdentity := poolIdentity(next.Adapter, next.Field, next.Value)
			if nextIdentity != currentIdentity {
				if poolItemIsReferenced(*cfg, current.ID) {
					return newError(ErrPoolItemInUse, "configuration pool item is referenced by a preset", current.ID)
				}
				if duplicate := findPoolIdentity(cfg.Pool.Items, nextIdentity); duplicate >= 0 && duplicate != index {
					return newError(ErrDuplicatePoolItem, "configuration pool item already exists", cfg.Pool.Items[duplicate].ID)
				}
				cfg.Pool.Ignored = removeIgnoredIdentity(cfg.Pool.Ignored, nextIdentity)
			}
			next.UpdatedAt = s.now().UTC().Format(time.RFC3339Nano)
			cfg.Pool.Items[index] = next
			return nil
		}

		if request.Adapter == nil || request.Field == nil || request.Value == nil {
			return newError(ErrInvalidEnvironment, "pool item adapter, field, and value are required", "")
		}
		if err := validatePoolValue(*request.Adapter, *request.Field, *request.Value); err != nil {
			return err
		}
		identity := poolIdentity(*request.Adapter, *request.Field, *request.Value)
		if index := findPoolIdentity(cfg.Pool.Items, identity); index >= 0 {
			return newError(ErrDuplicatePoolItem, "configuration pool item already exists", cfg.Pool.Items[index].ID)
		}
		cfg.Pool.Ignored = removeIgnoredIdentity(cfg.Pool.Ignored, identity)
		id, err := s.idGenerator("pool_")
		if err != nil {
			return err
		}
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		item := PoolItem{
			ID: id, Adapter: *request.Adapter, Field: *request.Field, Value: *request.Value,
			CreatedAt: timestamp, UpdatedAt: timestamp,
		}
		if request.Name != nil {
			item.Name = *request.Name
		}
		if request.Description != nil {
			item.Description = *request.Description
		}
		cfg.Pool.Items = append(cfg.Pool.Items, item)
		return nil
	})
}

func (s *Service) DeletePoolItem(ctx context.Context, request DeletePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		index := findPoolItemIndex(cfg.Pool.Items, request.ID)
		if index < 0 {
			return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
		}
		if poolItemIsReferenced(*cfg, request.ID) {
			return newError(ErrPoolItemInUse, "configuration pool item is referenced by a preset", request.ID)
		}
		cfg.Pool.Items = append(cfg.Pool.Items[:index], cfg.Pool.Items[index+1:]...)
		return nil
	})
}

func (s *Service) IgnorePoolItem(ctx context.Context, request IgnorePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		index := findPoolItemIndex(cfg.Pool.Items, request.ID)
		if index < 0 {
			return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
		}
		item := cfg.Pool.Items[index]
		if poolItemIsReferenced(*cfg, item.ID) {
			return newError(ErrPoolItemInUse, "configuration pool item is referenced by a preset", item.ID)
		}
		cfg.Pool.Items = append(cfg.Pool.Items[:index], cfg.Pool.Items[index+1:]...)
		cfg.Pool.Ignored = append(cfg.Pool.Ignored, IgnoredPoolItem{
			Adapter: item.Adapter, Field: item.Field, Value: item.Value,
			IgnoredAt: s.now().UTC().Format(time.RFC3339Nano),
		})
		return nil
	})
}

func (s *Service) RestoreIgnoredPoolItem(ctx context.Context, request RestoreIgnoredPoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		if err := validatePoolValue(request.Adapter, request.Field, request.Value); err != nil {
			return err
		}
		identity := poolIdentity(request.Adapter, request.Field, request.Value)
		index := findIgnoredIdentity(cfg.Pool.Ignored, identity)
		if index < 0 {
			return newError(ErrIgnoredPoolItemNotFound, "ignored configuration pool item not found", request.Field)
		}
		if active := findPoolIdentity(cfg.Pool.Items, identity); active >= 0 {
			return newError(ErrDuplicatePoolItem, "configuration pool item already exists", cfg.Pool.Items[active].ID)
		}
		id, err := s.idGenerator("pool_")
		if err != nil {
			return err
		}
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		cfg.Pool.Items = append(cfg.Pool.Items, PoolItem{
			ID: id, Adapter: request.Adapter, Field: request.Field, Value: request.Value,
			Name: request.Name, Description: request.Description,
			CreatedAt: timestamp, UpdatedAt: timestamp,
		})
		cfg.Pool.Ignored = append(cfg.Pool.Ignored[:index], cfg.Pool.Ignored[index+1:]...)
		return nil
	})
}

func (s *Service) ReplacePoolItem(ctx context.Context, request ReplacePoolItemRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		sourceIndex := findPoolItemIndex(cfg.Pool.Items, request.ID)
		if sourceIndex < 0 {
			return newError(ErrPoolItemNotFound, "configuration pool item not found", request.ID)
		}
		if err := validatePoolValue(request.Adapter, request.Field, request.Value); err != nil {
			return err
		}
		source := cfg.Pool.Items[sourceIndex]
		targetIdentity := poolIdentity(request.Adapter, request.Field, request.Value)
		if targetIdentity == poolIdentity(source.Adapter, source.Field, source.Value) {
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
		if request.DeleteSource && len(selected) != len(references) {
			return newError(ErrPoolItemInUse, "all preset references must migrate before deleting the source pool item", source.ID)
		}

		targetIndex := findPoolIdentity(cfg.Pool.Items, targetIdentity)
		var targetID string
		if targetIndex >= 0 {
			targetID = cfg.Pool.Items[targetIndex].ID
		} else {
			id, err := s.idGenerator("pool_")
			if err != nil {
				return err
			}
			timestamp := s.now().UTC().Format(time.RFC3339Nano)
			targetID = id
			cfg.Pool.Ignored = removeIgnoredIdentity(cfg.Pool.Ignored, targetIdentity)
			cfg.Pool.Items = append(cfg.Pool.Items, PoolItem{
				ID: id, Adapter: request.Adapter, Field: request.Field, Value: request.Value,
				Name: request.Name, Description: request.Description,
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
			sourceIndex = findPoolItemIndex(cfg.Pool.Items, source.ID)
			cfg.Pool.Items = append(cfg.Pool.Items[:sourceIndex], cfg.Pool.Items[sourceIndex+1:]...)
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
		if poolIdentity(item.Adapter, item.Field, item.Value) == identity {
			return index
		}
	}
	return -1
}

func findIgnoredIdentity(items []IgnoredPoolItem, identity string) int {
	for index, item := range items {
		if poolIdentity(item.Adapter, item.Field, item.Value) == identity {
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
	return len(poolReferencePresetIDs(cfg, id)) > 0
}

func poolReferencePresetIDs(cfg Config, id string) map[string]struct{} {
	result := make(map[string]struct{})
	for _, preset := range cfg.Presets {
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

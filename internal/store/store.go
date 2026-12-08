package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Store 管理单个 JSON 配置文件的读写。所有写操作先改内存再落盘(全量覆盖写)。
type Store struct {
	path string
}

// New 用给定配置文件路径构造 Store。
func New(path string) *Store {
	return &Store{path: path}
}

// Load 读取配置。文件不存在时返回一个已初始化的空 Config(Version=1),不视为错误。
// JSON 损坏时返回错误。
func (s *Store) Load() (Config, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{
			Version:                    1,
			Workspaces:                 []string{},
			Projects:                   []Project{},
			EnvironmentPoolScanRoots:   []EnvironmentPoolScanRoot{},
			EnvironmentPoolScanSources: []string{},
		}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if cfg.Workspaces == nil {
		cfg.Workspaces = []string{}
	}
	if cfg.Projects == nil {
		cfg.Projects = []Project{}
	}
	if cfg.Groups == nil {
		cfg.Groups = []LaunchGroup{}
	}
	if cfg.EnvironmentPoolScanRoots == nil {
		cfg.EnvironmentPoolScanRoots = []EnvironmentPoolScanRoot{}
	}
	if cfg.EnvironmentPoolScanSources == nil {
		cfg.EnvironmentPoolScanSources = []string{}
	}
	for i := range cfg.Projects {
		cfg.Projects[i] = NormalizeProjectCommands(cfg.Projects[i])
	}
	for i := range cfg.Groups {
		for j := range cfg.Groups[i].Items {
			if cfg.Groups[i].Items[j].CommandID == "" {
				cfg.Groups[i].Items[j].CommandID = DefaultCommandID
			}
		}
	}
	return cfg, nil
}

// save 全量写回,先写临时文件再 rename,保证原子性。
func (s *Store) save(cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Add 新增项目。若已存在相同 Path(以 IDForPath 判重),则忽略(幂等)。
// 自动为项目分配基于 Path 的 ID。
func (s *Store) Add(p Project) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	p.ID = IDForPath(p.Path)
	p = NormalizeProjectCommands(p)
	for _, existing := range cfg.Projects {
		if existing.ID == p.ID {
			return nil // 已存在,幂等返回
		}
	}
	cfg.Projects = append(cfg.Projects, p)
	return s.save(cfg)
}

// Update 按 ID 覆盖已存在的项目。找不到则返回错误。
func (s *Store) Update(p Project) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	for i := range cfg.Projects {
		if cfg.Projects[i].ID == p.ID {
			cfg.Projects[i] = NormalizeProjectCommands(p)
			return s.save(cfg)
		}
	}
	return errors.New("store: project not found: " + p.ID)
}

// Remove 按 ID 删除项目。找不到视为成功(幂等)。
func (s *Store) Remove(id string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	out := cfg.Projects[:0]
	for _, p := range cfg.Projects {
		if p.ID != id {
			out = append(out, p)
		}
	}
	cfg.Projects = out
	return s.save(cfg)
}

// ResetProjects 清空项目和启动分组,保留工作区等其它配置。
func (s *Store) ResetProjects() error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	cfg.Projects = []Project{}
	cfg.Groups = []LaunchGroup{}
	return s.save(cfg)
}

// SetWorkspaces 覆盖工作区根目录列表。
func (s *Store) SetWorkspaces(dirs []string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	cfg.Workspaces = dirs
	return s.save(cfg)
}

// SetSettings 覆盖跨项目应用偏好。
func (s *Store) SetSettings(settings AppSettings) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	cfg.Settings = settings
	return s.save(cfg)
}

func (s *Store) SetEnvironmentPoolScanRoots(roots []EnvironmentPoolScanRoot) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	cfg.EnvironmentPoolScanRoots = append([]EnvironmentPoolScanRoot(nil), roots...)
	return s.save(cfg)
}

func (s *Store) SetEnvironmentPoolScanSources(sources []string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	unique := make(map[string]struct{}, len(sources))
	for _, source := range sources {
		source = strings.TrimSpace(source)
		if source != "" {
			unique[source] = struct{}{}
		}
	}
	cfg.EnvironmentPoolScanSources = make([]string, 0, len(unique))
	for source := range unique {
		cfg.EnvironmentPoolScanSources = append(cfg.EnvironmentPoolScanSources, source)
	}
	sort.Strings(cfg.EnvironmentPoolScanSources)
	return s.save(cfg)
}

// SaveGroup 新增或覆盖一个启动分组。ID 为空时自动生成。
func (s *Store) SaveGroup(g LaunchGroup) (LaunchGroup, error) {
	cfg, err := s.Load()
	if err != nil {
		return LaunchGroup{}, err
	}
	for i := range g.Items {
		if g.Items[i].CommandID == "" {
			g.Items[i].CommandID = DefaultCommandID
		}
	}
	if g.ID == "" {
		for i := 0; ; i++ {
			candidate := IDForPath(fmt.Sprintf("group:%s:%d", g.Name, i))[:12]
			exists := false
			for _, existing := range cfg.Groups {
				if existing.ID == candidate {
					exists = true
					break
				}
			}
			if !exists {
				g.ID = candidate
				break
			}
		}
	}
	for i := range cfg.Groups {
		if cfg.Groups[i].ID == g.ID {
			cfg.Groups[i] = g
			return g, s.save(cfg)
		}
	}
	cfg.Groups = append(cfg.Groups, g)
	return g, s.save(cfg)
}

// RemoveGroup 按 ID 删除分组。找不到视为成功。
func (s *Store) RemoveGroup(id string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	out := cfg.Groups[:0]
	for _, g := range cfg.Groups {
		if g.ID != id {
			out = append(out, g)
		}
	}
	cfg.Groups = out
	return s.save(cfg)
}

// SetProjectPinned 置顶/取消置顶项目。置顶时序号取当前最大值+1(追加到末尾),已置顶则不变。
func (s *Store) SetProjectPinned(id string, pinned bool) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	idx := -1
	max := 0
	for i := range cfg.Projects {
		if cfg.Projects[i].PinnedOrder > max {
			max = cfg.Projects[i].PinnedOrder
		}
		if cfg.Projects[i].ID == id {
			idx = i
		}
	}
	if idx == -1 {
		return errors.New("store: project not found: " + id)
	}
	if pinned {
		if cfg.Projects[idx].PinnedOrder == 0 {
			cfg.Projects[idx].PinnedOrder = max + 1
		}
	} else {
		cfg.Projects[idx].PinnedOrder = 0
	}
	return s.save(cfg)
}

// ReorderPinned 按传入 ID 顺序重排置顶项目的序号为 1..N。不在列表内的项目不动。
func (s *Store) ReorderPinned(orderedIDs []string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	rank := make(map[string]int, len(orderedIDs))
	for i, id := range orderedIDs {
		rank[id] = i + 1
	}
	for i := range cfg.Projects {
		if r, ok := rank[cfg.Projects[i].ID]; ok {
			cfg.Projects[i].PinnedOrder = r
		}
	}
	return s.save(cfg)
}

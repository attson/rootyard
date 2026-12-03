package main

import (
	"context"
	"path"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rootyard/internal/docker"
)

type ContainerFileTransfer struct {
	Cancelled bool   `json:"cancelled"`
	Path      string `json:"path"`
}

func (a *App) containerFileContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, timeout)
}

func (a *App) ListContainerFiles(id, dir string) ([]docker.FileEntry, error) {
	ctx, cancel := a.containerFileContext(30 * time.Second)
	defer cancel()
	return a.docker.ListFiles(ctx, id, dir)
}

func (a *App) ReadContainerFile(id, p string, maxBytes int) (docker.FileData, error) {
	ctx, cancel := a.containerFileContext(30 * time.Second)
	defer cancel()
	return a.docker.ReadFile(ctx, id, p, maxBytes)
}

func (a *App) WriteContainerFile(id, p string, data []byte, expectedVersion string) (docker.FileData, error) {
	ctx, cancel := a.containerFileContext(30 * time.Second)
	defer cancel()
	return a.docker.WriteFile(ctx, id, p, data, expectedVersion)
}

func (a *App) UploadContainerFile(id, dir string) (ContainerFileTransfer, error) {
	picker := a.containerOpenDialog
	if picker == nil {
		picker = runtime.OpenFileDialog
	}
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	source, err := picker(parent, runtime.OpenDialogOptions{Title: "Rootyard"})
	if err != nil {
		return ContainerFileTransfer{}, err
	}
	if source == "" {
		return ContainerFileTransfer{Cancelled: true}, nil
	}
	ctx, cancel := a.containerFileContext(2 * time.Minute)
	defer cancel()
	dest, err := a.docker.UploadFile(ctx, id, dir, source)
	return ContainerFileTransfer{Path: dest}, err
}

func (a *App) DownloadContainerFile(id, p string) (ContainerFileTransfer, error) {
	picker := a.containerSaveDialog
	if picker == nil {
		picker = runtime.SaveFileDialog
	}
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	dest, err := picker(parent, runtime.SaveDialogOptions{Title: "Rootyard", DefaultFilename: path.Base(p)})
	if err != nil {
		return ContainerFileTransfer{}, err
	}
	if dest == "" {
		return ContainerFileTransfer{Cancelled: true}, nil
	}
	ctx, cancel := a.containerFileContext(2 * time.Minute)
	defer cancel()
	return ContainerFileTransfer{Path: dest}, a.docker.DownloadFile(ctx, id, p, dest)
}

func (a *App) CreateContainerFile(id, p string) error {
	ctx, cancel := a.containerFileContext(30 * time.Second)
	defer cancel()
	return a.docker.CreateFile(ctx, id, p)
}
func (a *App) MkdirContainer(id, p string) error {
	ctx, cancel := a.containerFileContext(30 * time.Second)
	defer cancel()
	return a.docker.Mkdir(ctx, id, p)
}
func (a *App) SearchContainerFiles(id, root, query string, limit int) (docker.FileSearchResults, error) {
	ctx, cancel := a.containerFileContext(30 * time.Second)
	defer cancel()
	return a.docker.SearchFiles(ctx, id, root, query, limit)
}

func (a *App) RenameContainerPath(id, from, to string) error {
	ctx, cancel := a.containerFileContext(2 * time.Minute)
	defer cancel()
	return a.docker.RenamePath(ctx, id, from, to)
}

func (a *App) RemoveContainerPath(id, p string, recursive bool) error {
	ctx, cancel := a.containerFileContext(2 * time.Minute)
	defer cancel()
	return a.docker.RemovePath(ctx, id, p, recursive)
}

func (a *App) CopyContainerPath(id, from, to string) (string, error) {
	ctx, cancel := a.containerFileContext(2 * time.Minute)
	defer cancel()
	return a.docker.CopyPath(ctx, id, from, to)
}

func (a *App) MoveContainerPath(id, from, to string) (string, error) {
	ctx, cancel := a.containerFileContext(2 * time.Minute)
	defer cancel()
	return a.docker.MovePath(ctx, id, from, to)
}

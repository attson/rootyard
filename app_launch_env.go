package main

import "rootyard/internal/projectenv"

func (a *App) SaveEnvironmentLaunchEnvPreset(request projectenv.SaveLaunchEnvPresetRequest) (projectenv.Document, error) {
	return a.envService.SaveLaunchEnvPreset(a.environmentContext(), request)
}

func (a *App) DeleteEnvironmentLaunchEnvPreset(request projectenv.DeleteLaunchEnvPresetRequest) (projectenv.Document, error) {
	return a.envService.DeleteLaunchEnvPreset(a.environmentContext(), request)
}

package main

import "rootyard/internal/projectenv"

func (a *App) SaveEnvironmentSettingFields(request projectenv.SaveSettingFieldsRequest) (projectenv.Document, error) {
	return a.envService.SaveSettingFields(a.environmentContext(), request)
}

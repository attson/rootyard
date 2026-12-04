package main

import "rootyard/internal/projectenv"

func (a *App) SaveEnvironmentMCPServer(request projectenv.SaveMCPServerRequest) (projectenv.Document, error) {
	return a.envService.SaveMCPServer(a.environmentContext(), request)
}
func (a *App) DeleteEnvironmentMCPServer(revision, id string) (projectenv.Document, error) {
	return a.envService.DeleteMCPServer(a.environmentContext(), revision, id)
}
func (a *App) ImportEnvironmentToolMCPServers(request projectenv.ImportToolMCPServersRequest) (projectenv.Document, error) {
	return a.envService.ImportToolMCPServers(a.environmentContext(), request)
}
func (a *App) PlanEnvironmentTool(request projectenv.ToolPlanRequest) (projectenv.ToolPlan, error) {
	return a.envService.PlanTool(a.environmentContext(), request)
}
func (a *App) ApplyEnvironmentToolPlan(plan projectenv.ToolPlan) (projectenv.ToolApplyResult, error) {
	return a.envService.ApplyToolPlan(a.environmentContext(), plan)
}
func (a *App) GetEnvironmentToolHistory(targetID, tool string) ([]projectenv.ToolHistoryEntry, error) {
	return a.envService.ToolHistory(a.environmentContext(), targetID, tool)
}
func (a *App) RollbackEnvironmentTool(id string) (projectenv.ToolApplyResult, error) {
	return a.envService.RollbackTool(a.environmentContext(), id)
}

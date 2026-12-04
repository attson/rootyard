package main

import "rootyard/internal/projectenv"

func (a *App) EstimateEnvironmentTokens(request projectenv.TokenEstimateRequest) (projectenv.TokenEstimateResult, error) {
	return a.envService.EstimateTokens(a.environmentContext(), request)
}

//go:build !js

package app

import "context"

func generateAILayoutForPlatform(ctx context.Context, cfg AIConfig, chipName, prompt string, base *Project) (AILayoutResult, error) {
	res, err := GenerateAILayout(ctx, cfg, chipName, prompt, base)
	if err != nil {
		return AILayoutResult{}, err
	}
	return *res, nil
}

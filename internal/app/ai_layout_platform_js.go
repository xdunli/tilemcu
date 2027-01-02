//go:build js && !ai_worker

package app

import (
	"context"
	"errors"
)

func generateAILayoutForPlatform(_ context.Context, cfg AIConfig, chipName, prompt string, base *Project) (AILayoutResult, error) {
	resp, err := runAIWorker(AIWorkerRequest{
		Op:        aiWorkerOpLayout,
		Project:   base,
		Config:    NormalizeAIConfig(cfg),
		ChipName:  chipName,
		Prompt:    prompt,
		AuthToken: aiCloudAuthToken(),
	})
	if err != nil {
		return AILayoutResult{}, err
	}
	if resp.Error != "" {
		return AILayoutResult{}, errors.New(resp.Error)
	}
	if resp.Layout == nil {
		return AILayoutResult{}, errors.New("AI 布局模块没有返回结果")
	}
	return *resp.Layout, nil
}

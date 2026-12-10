package provider

import "github.com/nikhilsaxena04/omni-router/config"

type DeepSeekProvider struct {
	*OpenAIProvider
}

func NewDeepSeekProvider(cfg *config.ProviderConfig, name string) *DeepSeekProvider {
	return &DeepSeekProvider{
		OpenAIProvider: NewOpenAIProvider(cfg, name),
	}
}

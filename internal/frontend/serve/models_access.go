package serve

import "reasonix/internal/contract/config"

// providerListedModels is the model set a provider offers for catalogs: its
// chat models when declared, otherwise its full model list.
func providerListedModels(p *config.ProviderEntry) []string {
	models := p.ChatModelList()
	if len(models) == 0 {
		models = p.ModelList()
	}
	return models
}

// providerHasCurrentModel keeps the session's current model listed even when
// its connection is outside provider_access, so a picker can still show it.
func providerHasCurrentModel(provider string, models []string, current, label string) bool {
	if current == "" {
		return false
	}
	if provider == current {
		return true
	}
	for _, model := range models {
		if provider+"/"+model == current || (current == label && model == label) {
			return true
		}
	}
	return false
}

// providerVisibleInModelList reports whether a configured provider may offer
// its models: it is in provider_access, or it holds the current model.
func providerVisibleInModelList(cfg *config.Config, p *config.ProviderEntry, models []string, current, label string) bool {
	return cfg.ProviderAdded(p.Name) || providerHasCurrentModel(p.Name, models, current, label)
}

// modelCountsFor counts each model across the providers /models may list; the
// picker uses the count to recognise a model unique to one provider.
func modelCountsFor(cfg *config.Config, scope modelScope, current, label string) map[string]int {
	counts := make(map[string]int)
	for i := range cfg.Providers {
		p := &cfg.Providers[i]
		if !p.Configured() || !scope.has(p.Kind) {
			continue
		}
		models := providerListedModels(p)
		if !providerVisibleInModelList(cfg, p, models, current, label) {
			continue
		}
		for _, model := range models {
			counts[model]++
		}
	}
	return counts
}

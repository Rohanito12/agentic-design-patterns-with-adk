package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type agentPromptConfig struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Instruction string `json:"instruction"`
	OutputKey   string `json:"output_key,omitempty"`
}

type promptsConfig struct {
	InputText   string              `json:"input_text"`
	Researchers []agentPromptConfig `json:"researchers"`
	Merger      agentPromptConfig   `json:"merger"`
}

func loadPromptsConfig(path string) (promptsConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return promptsConfig{}, fmt.Errorf("read prompts config %q: %w", path, err)
	}

	var cfg promptsConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return promptsConfig{}, fmt.Errorf("parse prompts config %q: %w", path, err)
	}

	if cfg.InputText == "" {
		return promptsConfig{}, fmt.Errorf("prompts config %q: input_text is required", path)
	}
	if len(cfg.Researchers) == 0 {
		return promptsConfig{}, fmt.Errorf("prompts config %q: at least one researcher is required", path)
	}
	for i, r := range cfg.Researchers {
		if r.Name == "" || r.Instruction == "" || r.OutputKey == "" {
			return promptsConfig{}, fmt.Errorf("prompts config %q: researchers[%d] must define name, instruction, and output_key", path, i)
		}
	}
	if cfg.Merger.Name == "" || cfg.Merger.Instruction == "" {
		return promptsConfig{}, fmt.Errorf("prompts config %q: merger must define name and instruction", path)
	}

	return cfg, nil
}

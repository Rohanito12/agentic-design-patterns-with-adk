package main

import (
	"context"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/geminitool"
	"google.golang.org/genai"

	"github.com/joho/godotenv"
)

func main() {
    ctx := context.Background()
	_ = godotenv.Load()
    model, err := gemini.NewModel(ctx, "gemini-flash-lite-latest", &genai.ClientConfig{
        APIKey: os.Getenv("GOOGLE_API_KEY"),
    })
    if err != nil {
        log.Fatalf("Failed to create model: %v", err)
    }

    timeAgentCfg:= AgentConfig {
		name: "hello_time_agent",
		model: model,
		description:"Tells the current time in a specified city.",
		instruction: "You are a helpful assistant that tells the current time in a city.",
		tools: []tool.Tool{
            geminitool.GoogleSearch{},
        },
	}

	timeAgent, err := newAgent(timeAgentCfg)

    config := &launcher.Config{
        AgentLoader: agent.NewSingleLoader(timeAgent),
    }

    l := full.NewLauncher()
    if err = l.Execute(ctx, config, os.Args[1:]); err != nil {
        log.Fatalf("Run failed: %v\n\n%s", err, l.CommandLineSyntax())
    }
}

func newAgent(acfg AgentConfig) (agent.Agent, error) {
	agent, err := llmagent.New(llmagent.Config{
        Name:        acfg.name,
        Model:       acfg.model,
        Description: acfg.description,
        Instruction: acfg.instruction,
        Tools: acfg.tools,
    })

	 if err != nil {
        log.Fatalf("Failed to create agent: %v", err)
    }

	return agent, nil
}


type AgentConfig struct {
	name string
	model model.LLM
	description string
	instruction string
	tools []tool.Tool
}
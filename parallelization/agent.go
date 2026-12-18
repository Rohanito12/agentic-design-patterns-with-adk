package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagents/parallelagent"
	"google.golang.org/adk/v2/agent/workflowagents/sequentialagent"
	"google.golang.org/adk/v2/tool"
	//"google.golang.org/adk/v2/tool/geminitool"
	//"google.golang.org/adk/v2/tool/functiontool"

	// "google.golang.org/adk/v2/cmd/launcher"
	// "google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/genai"

	"github.com/joho/godotenv"
)

func main() {
	ctx := context.Background()
	_ = godotenv.Load("../.env")
	rawModel, err := gemini.NewModel(ctx, "gemini-4-hydrogen", &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		log.Fatalf("failed to create model: %v", err)
	}

	model := newThrottledModel(rawModel, 10, 3)

	cfg, err := loadPromptsConfig("prompts.json")
	if err != nil {
		log.Fatalf("failed to load prompts config: %v", err)
	}

	// Search tool instance for all researchers.
	searchTool, err := newTavilySearchTool(os.Getenv("TAVILY_API_KEY"))
	if err != nil {
		log.Fatalf("failed to create search tool: %v", err)
	}

	//------------- Define Researcher Sub-Agents (to run in parallel)---------------
	researcherAgents := make([]agent.Agent, 0, len(cfg.Researchers))
	for _, rCfg := range cfg.Researchers {
		researcher, err := llmagent.New(llmagent.Config{
			Name:        rCfg.Name,
			Model:       model,
			Description: rCfg.Description,
			Instruction: rCfg.Instruction,
			Tools:       []tool.Tool{searchTool},
			OutputKey:   rCfg.OutputKey,
		})
		if err != nil {
			log.Fatalf("failed to create researcher agent %q: %v", rCfg.Name, err)
		}
		researcherAgents = append(researcherAgents, researcher)
	}

	// Create a ParallelAgent to run all researchers concurrently
	parallelResearchAgent, err := parallelagent.New(parallelagent.Config{
		AgentConfig: agent.Config{
			Name:        "ParallelWebResearchAgent",
			Description: "Runs multiple research agents in parallel to gather information.",
			SubAgents:   researcherAgents,
		},
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	// Define the merger agent
	mergerAgent, err := llmagent.New(llmagent.Config{
		Name:        cfg.Merger.Name,
		Model:       model,
		Description: cfg.Merger.Description,
		Instruction: cfg.Merger.Instruction,
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	sequentialPipelineAgent, err := sequentialagent.New(sequentialagent.Config{
		AgentConfig: agent.Config{
			Name: "ResearchAndSynthesisPipeline",
			// Run parallel research first, then merge
			SubAgents:   []agent.Agent{parallelResearchAgent, mergerAgent},
			Description: "Coodinates parallel ressearch and synthesizes the results.",
		},
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	r, err := runner.NewInMemory("parallelization", sequentialPipelineAgent)
	if err != nil {
		log.Fatalf("failed to create in mem runner: %v", err)
	}

	msg := genai.NewContentFromText(cfg.InputText, genai.RoleUser)

	for event, err := range r.Run(ctx, "user-1", "session-1", msg, agent.RunConfig{}) {
		if err != nil {
			log.Fatalf("Agent error: %v", err)
		}
		if event.Content != nil {
			for _, part := range event.Content.Parts {
				if part.Text != "" {
					fmt.Printf("[%s]: %s\n", event.Author, part.Text)
				}
			}
		}
	}
}

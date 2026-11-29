package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagents/sequentialagent"
	// "google.golang.org/adk/v2/cmd/launcher"
	// "google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/genai"

	"github.com/joho/godotenv"
)

func main() {
	ctx := context.Background()
	_ = godotenv.Load()
	m, err := gemini.NewModel(ctx, "gemini-3.5-flash-lite", &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		log.Fatalf("Failed to create model: %v", err)
	}

	extractAgent, err := llmagent.New(llmagent.Config{
		Name:        "spec_extractor",
		Model:       m,
		Description: "Extracts technical specifications from text.",
		Instruction: "Extract the technical specifications from the user's text.",
		OutputKey:   "specifications", // saves output to session state["specifications"]
	})

	finalOutput := &genai.Schema{
		Type:        genai.TypeObject,
		Description: "Schema for a technical specification.",
		Properties: map[string]*genai.Schema{
			"cpu": {
				Type:        genai.TypeString,
				Description: "CPU from a technical specification.",
			},
			"memory": {
				Type:        genai.TypeString,
				Description: "Amount RAM mentioned in a technical specification.",
			},
			"storage": {
				Type:        genai.TypeString,
				Description: "Amount of storage described in a technical specification.",
			},
		},
	}

	transformAgent, err := llmagent.New(llmagent.Config{
		Name:         "json_transformer",
		Model:        m,
		Description:  "Transforms specifications into JSON.",
		Instruction:  "Transforms the following specifications into a JSON object with 'cpu', 'memory', and 'storage' as keys: \n\n{specifications}",
		OutputKey:    "final_json",
		OutputSchema: finalOutput,
	})

	chainAgent, err := sequentialagent.New(sequentialagent.Config{
		AgentConfig: agent.Config{
			Name:        "spec_pipeline",
			Description: "Extracts specs and formats them as JSON.",
			SubAgents:   []agent.Agent{extractAgent, transformAgent},
		},
	})

	r, err := runner.NewInMemory("prompt-chaining-app", chainAgent)
	if err != nil {
		log.Fatal(err)
	}

	inputText := "The new laptop model features a 3.5GHz octa-core processor, 16B of RAM, and a 1TB NVMe SSD."
	//inputText := "skibidi 12T, for a bobidi 2hz with the dissipi hubbiti wibbly 1T."
	msg := genai.NewContentFromText(inputText, genai.RoleUser)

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

	// config := &launcher.Config{
	//     AgentLoader: agent.NewSingleLoader(chainAgent),
	// }

	// l := full.NewLauncher()
	// if err = l.Execute(ctx, config, os.Args[1:]); err != nil {
	//     log.Fatalf("Run failed: %v\n\n%s", err, l.CommandLineSyntax())
	// }
}

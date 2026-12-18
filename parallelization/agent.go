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
	rawModel, err := gemini.NewModel(ctx, "gemini-3.5-flash-lite", &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		log.Fatalf("failed to create model: %v", err)
	}

	model := newThrottledModel(rawModel, 10, 3)

	// Search tool instance for all researchers.
	searchTool, err := newTavilySearchTool(os.Getenv("TAVILY_API_KEY"))
	if err != nil {
		log.Fatalf("failed to create search tool: %v", err)
	}

	//------------- Define Researcher Sub-Agents (to run in parallel)---------------

	// Researcher 1: Renewable Energy
	researcherAgent1, err := llmagent.New(llmagent.Config{
		Name:        "RenewableEnergyResearcher",
		Model:       model,
		Description: "Researches renewable energy sources.",
		Instruction: "You are an AI Research Assistant specializing in energy. Research the latest advancements in 'renewable energy sources'. Use the web_search tool provided. Summarize your key findings concisely (1-2 sentences). Output *only* the summary.",
		Tools:       []tool.Tool{searchTool},
		OutputKey:   "renewable_energy_result",
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	// Researcher 2: Electric Vehicle
	researcherAgent2, err := llmagent.New(llmagent.Config{
		Name:        "EVResearcher",
		Model:       model,
		Description: "Researches electric vehicles technology.",
		Instruction: "You are an AI Research Assistant specializing in transportation. Research the latest developments in 'electric vehicle technology'. Use the web_search tool provided. Summarize your key findings concisely (1-2 sentences). Output *only* the summary.",
		Tools:       []tool.Tool{searchTool},
		OutputKey:   "ev_technology_result",
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	// Researcher 3: Carbon Capture
	researcherAgent3, err := llmagent.New(llmagent.Config{
		Name:        "CarbonCaptureResearcher",
		Model:       model,
		Description: "Researches carbon capture methods.",
		Instruction: "You are an AI Research Assistant specializing in climate solutions. Research the current state of 'carbon capture methods'. Use the web_search tool provided. Summarize your key findings concisely (1-2 sentences). Output *only* the summary.",
		Tools:       []tool.Tool{searchTool},
		OutputKey:   "carbon_capture_result",
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	// Create a ParallelAgent to run all researchers concurrently
	parallelResearchAgent, err := parallelagent.New(parallelagent.Config{
		AgentConfig: agent.Config{
			Name:        "ParallelWebResearchAgent",
			Description: "Runs multiple research agents in parallel to gather information.",
			SubAgents:   []agent.Agent{researcherAgent1, researcherAgent2, researcherAgent3},
		},
	})

	if err != nil {
		log.Fatalf("failed to create a new agent: %v", err)
	}

	// Define the merger agent
	mergerAgent, err := llmagent.New(llmagent.Config{
		Name:  "SynthesisAgent",
		Model: model,
		Instruction: `
		You are an AI Assistant responsible for combining
		research findings into a structured report.
		Your primary task is to synthesize the following research summaries,
		clearly attributing findings to their source areas. Structure your
		response using headings for each topic. Ensure the report is coherent
		and integrates the key points smoothly.
		**Crucially: Your entire response MUST be grounded *exclusively* on
		the information provided in the 'Input Summaries' below. Do NOT add
		any external knowledge, facts, or details not present in these
		specific summaries.**
		**Input Summaries:**
		* **Renewable Energy:**
		{renewable_energy_result}
		* **Electric Vehicles:**
		{ev_technology_result}
		* **Carbon Capture:**
		{carbon_capture_result}
		**Output Format:**
		## Summary of Recent Sustainable Technology Advancements
		### Renewable Energy Findings
		(Based on RenewableEnergyResearcher's findings)
		[Synthesize and elaborate *only* on the renewable energy input
		summary provided above.]
		### Electric Vehicle Findings
		(Based on EVResearcher's findings)
		[Synthesize and elaborate *only* on the EV input summary provided
		above.]
		### Carbon Capture Findings
		(Based on CarbonCaptureResearcher's findings)
		[Synthesize and elaborate *only* on the carbon capture input summary
		provided above.]
		### Overall Conclusion
		[Provide a brief (1-2 sentence) concluding statement that connects
		*only* the findings presented above.]
		Output *only* the structured report following this format. Do not
		include introductory or concluding phrases outside this structure,
		and strictly adhere to using only the provided input summary content.
		`,
		Description: "Combines research findings from parallel agents into a structured, cited report, strictly grounded on provided inputs.",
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

	inputText := "Research and summarize recent advancements in sustainable technology."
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
}

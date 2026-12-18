package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

type searchArgs struct {
	Query string `json:"query"`
}

type searchItem struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

type searchResults struct {
	Results []searchItem `json:"results"`
}

func newTavilySearchTool(apiKey string) (tool.Tool, error) {
	if apiKey == "" {
		return nil, errors.New("TAVILY_API_KEY is empty")
	}

	// Safe for concurrent use across all parallel sub-agents.
	client := &http.Client{Timeout: 15 * time.Second}

	handler := func(ctx agent.Context, args searchArgs) (searchResults, error) {
		payload, err := json.Marshal(map[string]any{
			"query":        args.Query,
			"search_depth": "basic", // should be 1 api credit per call
			"max_results":  3,
		})

		if err != nil {
			return searchResults{}, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(payload))
		if err != nil {
			return searchResults{}, err
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)

		resp, err := client.Do(req)
		if err != nil {
			return searchResults{}, fmt.Errorf("tavily request failed: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return searchResults{}, err
		}
		if resp.StatusCode != http.StatusOK {
			return searchResults{}, fmt.Errorf("tavily status %d: %s", resp.StatusCode, string(body))
		}

		var out searchResults
		if err := json.Unmarshal(body, &out); err != nil {
			return searchResults{}, fmt.Errorf("decode tavily response: %w", err)
		}
		return out, nil
	}

	return functiontool.New(
		functiontool.Config{
			Name:        "web_search",
			Description: "Search the web for recent information and returns relevant snippets with titles and URL",
		},
		handler,
	)
}

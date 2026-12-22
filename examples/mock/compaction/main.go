// Package main demonstrates key-free context compaction with non-destructive
// checkpoints using compaction.WrapStore and compaction.NewSlidingWindow.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ijaidev/gojent/compaction"
	"github.com/ijaidev/gojent/core/agent"
	"github.com/ijaidev/gojent/core/llm"
	"github.com/ijaidev/gojent/core/session"
	"github.com/ijaidev/gojent/providers/mockllm"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()

	rawStore := session.NewMemory()
	defer func() { _ = rawStore.Close() }()

	checkpoints := compaction.NewMemoryCheckpointStore()
	wrapped, err := compaction.WrapStore(rawStore, checkpoints)
	if err != nil {
		return fmt.Errorf("wrap session store: %w", err)
	}

	sess := session.Session{ID: "compaction-demo", ResourceID: "tenant-a"}
	if err := wrapped.Append(ctx, sess,
		llm.UserMessage("Turn 1 question"),
		llm.AssistantMessage("Turn 1 answer"),
		llm.UserMessage("Turn 2 question"),
		llm.AssistantMessage("Turn 2 answer"),
	); err != nil {
		return fmt.Errorf("seed session history: %w", err)
	}

	window, err := compaction.NewSlidingWindow(compaction.SlidingWindowConfig{
		MaxTurns: 2,
	})
	if err != nil {
		return fmt.Errorf("create sliding window: %w", err)
	}

	compactor, err := wrapped.Compactor(window)
	if err != nil {
		return fmt.Errorf("create checkpointing compactor: %w", err)
	}

	bot, err := agent.New(agent.Config{
		Name:      "compaction-assistant",
		Model:     mockllm.New("Turn 3 answer", "Turn 4 answer"),
		Store:     wrapped,
		Compactor: compactor,
	})
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	for _, prompt := range []string{"Turn 3 question", "Turn 4 question"} {
		resp, err := bot.Generate(ctx, prompt, agent.WithSession(sess.ID, sess.ResourceID))
		if err != nil {
			return fmt.Errorf("generate %q: %w", prompt, err)
		}
		fmt.Println(resp.Text)
	}

	materialized, err := wrapped.Load(ctx, sess)
	if err != nil {
		return fmt.Errorf("load materialized history: %w", err)
	}
	raw, err := rawStore.Load(ctx, sess)
	if err != nil {
		return fmt.Errorf("load raw history: %w", err)
	}

	fmt.Printf("active messages: %d, raw store messages: %d\n", len(materialized), len(raw))
	return nil
}

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SpitfireGG/GoClaude/internal/bootstrap"
	"github.com/SpitfireGG/GoClaude/internal/config"
	"github.com/SpitfireGG/GoClaude/internal/input"
	"github.com/SpitfireGG/GoClaude/internal/messages"
	"github.com/SpitfireGG/GoClaude/internal/query"
)

func main() {
	var (
		model         = flag.String("model", "", "model identifier to use")
		cwd           = flag.String("cwd", "", "working directory for the session")
		transcriptDir = flag.String("transcripts", "", "directory used for transcript files")
		maxTurns      = flag.Int("max-turns", 8, "maximum number of tool/assistant iterations per prompt")
	)

	flag.Parse()

	prompt, err := readPrompt(flag.Args())
	if err != nil {
		fatalf("read prompt: %v", err)
	}
	if strings.TrimSpace(prompt) == "" {
		printUsage()
		return
	}

	cfg, err := config.Load(config.Options{
		Model:         *model,
		CWD:           *cwd,
		TranscriptDir: *transcriptDir,
		MaxTurns:      *maxTurns,
		UseFakeLLM:    true,
	})
	if err != nil {
		fatalf("load config: %v", err)
	}

	app, err := bootstrap.New(cfg)
	if err != nil {
		fatalf("bootstrap application: %v", err)
	}

	routed := input.Route(prompt)
	if routed.Kind == input.KindSlash {
		output, handled := input.HandleBuiltinSlash(routed, app.Registry, app.Session)
		if handled {
			fmt.Println(output)
			return
		}
		fmt.Fprintf(os.Stderr, "unknown slash command: /%s\n", routed.Name)
		os.Exit(1)
	}

	result, err := app.Engine.Submit(context.Background(), app.Session, routed.Raw)
	if err != nil {
		fatalf("submit prompt: %v", err)
	}

	render(result.Events)
}

func readPrompt(args []string) (string, error) {
	if len(args) > 0 {
		return strings.TrimSpace(strings.Join(args, " ")), nil
	}

	info, err := os.Stdin.Stat()
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeCharDevice != 0 {
		return "", nil
	}

	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func render(events []query.Event) {
	for _, event := range events {
		switch event.Kind {
		case query.EventUserMessage:
			fmt.Printf("user> %s\n", messages.TextContent(*event.Message))
		case query.EventAssistantMessage:
			fmt.Printf("assistant> %s\n", messages.TextContent(*event.Message))
		case query.EventToolCall:
			if event.ToolUse != nil {
				fmt.Printf("tool[%s]> %v\n", event.ToolUse.Name, event.ToolUse.Input)
			}
		case query.EventToolResult:
			if event.Message != nil {
				if result, ok := messages.FirstToolResult(*event.Message); ok {
					fmt.Printf("tool-result> %s\n", result.Content)
				}
			}
		case query.EventFinalAnswer:
			fmt.Printf("assistant(final)> %s\n", event.FinalText)
		}
	}
}

func printUsage() {
	fmt.Println("usage: goclaude [flags] <prompt>")
	fmt.Println()
	fmt.Println("examples:")
	fmt.Println(`  goclaude "read README.md"`)
	fmt.Println(`  goclaude "/tools"`)
	fmt.Println(`  echo "bash ls -la" | goclaude`)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

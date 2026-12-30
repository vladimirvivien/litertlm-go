// tool-observer demonstrates standalone NewTool declarations, serialized
// lifecycle observation via WithToolObserver (ToolEvent), parallel dispatch
// with WithMaxConcurrentTools, and manual interception via
// WithReturnToolRequests.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

type cityArgs struct {
	City string `json:"city" description:"City name, e.g. 'Boston'"`
}

type cityWeather struct {
	City      string `json:"city"`
	Condition string `json:"condition"`
}

type cityTime struct {
	City      string `json:"city"`
	LocalTime string `json:"local_time"`
}

func main() {
	model := flag.String("model", "", "path to .litertlm model file (falls back to LITERTLM_MODEL env)")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set (e.g. litert-community/gemma3-1b-it-int4)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.21.0)")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding LiteRT-LM shared libs (falls back to LITERTLM_LIB env)")
	backend := flag.String("backend", "cpu", "inference backend (cpu | gpu)")
	concurrency := flag.Int("concurrency", 2, "maximum concurrent tool handlers via WithMaxConcurrentTools")
	manual := flag.Bool("manual", false, "intercept tool calls with WithReturnToolRequests(true) instead of auto-dispatching")
	prompt := flag.String("prompt", "Check the weather and local time in Boston, then summarize both.", "user prompt")
	flag.Parse()

	ctx := context.Background()

	resolvedLib := *libPath
	if *getLib != "" {
		staged, err := litertlm.FetchLib(ctx, "", "", *getLib)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fetch library: %v\n", err)
			os.Exit(1)
		}
		resolvedLib = staged
	}

	resolvedModel := *model
	if resolvedModel == "" {
		resolvedModel = os.Getenv("LITERTLM_MODEL")
	}
	if *getModel != "" {
		staged, err := litertlm.FetchModel(ctx, *getModel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fetch model: %v\n", err)
			os.Exit(1)
		}
		resolvedModel = staged
	}
	if resolvedModel == "" {
		fmt.Fprintln(os.Stderr, "--model or --get-model (or LITERTLM_MODEL env) is required")
		os.Exit(2)
	}

	// Standalone NewTool instances are not registered globally on Client.
	weatherTool, err := litertlm.NewTool("get_weather", "Get current weather for a city",
		func(_ context.Context, in cityArgs) (cityWeather, error) {
			return cityWeather{City: in.City, Condition: "clear, 18C"}, nil
		},
		litertlm.WithToolPolicy(litertlm.ToolPolicyInformOnError),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new weather tool: %v\n", err)
		os.Exit(1)
	}
	timeTool, err := litertlm.NewTool("get_time", "Get current local time for a city",
		func(_ context.Context, in cityArgs) (cityTime, error) {
			return cityTime{City: in.City, LocalTime: "10:30 AM"}, nil
		},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new time tool: %v\n", err)
		os.Exit(1)
	}

	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	client, err := litertlm.New(ctx,
		litertlm.WithLib(resolvedLib),
		litertlm.WithModel(resolvedModel),
		litertlm.WithBackend(*backend),
		litertlm.WithMaxTokens(2048),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new client: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = client.Close() }()

	chat, err := client.NewChat(ctx,
		litertlm.WithSystemPrompt("Use the provided tools whenever asked about weather or local time."),
		litertlm.WithTool(weatherTool, timeTool),
		litertlm.WithToolObserver(func(ev litertlm.ToolEvent) {
			switch ev.Kind {
			case litertlm.ToolEventCall:
				fmt.Printf("[observer] hop=%d call   tool=%s args=%v\n",
					ev.Hop, ev.Call.Function.Name, ev.Call.Function.Arguments)
			case litertlm.ToolEventResult:
				fmt.Printf("[observer] hop=%d result tool=%s dur=%v err=%v informed=%v\n",
					ev.Hop, ev.Call.Function.Name, ev.Duration, ev.Err, ev.Informed)
			}
		}),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new chat: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = chat.Close() }()

	var sendOpts []litertlm.RuntimeOption
	if *manual {
		sendOpts = append(sendOpts, litertlm.WithReturnToolRequests(true))
	} else {
		sendOpts = append(sendOpts, litertlm.WithMaxConcurrentTools(*concurrency))
	}

	reply, err := chat.Send(ctx, *prompt, sendOpts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send: %v\n", err)
		os.Exit(1)
	}

	if *manual && reply.HasToolCalls() {
		fmt.Println("Intercepted tool calls (WithReturnToolRequests):")
		for _, tc := range reply.ToolCalls() {
			fmt.Printf("  - %s(%v)\n", tc.Function.Name, tc.Function.Arguments)
		}
		return
	}

	fmt.Printf("\nReply: %s\n", reply.Text())
}

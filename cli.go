package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"thynote/internal/evals"
	"thynote/internal/pdf"
	"thynote/internal/providers"
	"thynote/internal/secrets"
	"thynote/internal/settings"
	"thynote/internal/store"
	"thynote/internal/telemetry"
)

const usage = `thynote — run without arguments to open the app.

  thynote report [--days 30] [--json]          usage & performance report
  thynote eval [--provider ollama] [--model m]  run evals (deterministic + agent)
        [--only text] [--pace 3s] [--runs 5] [--report out.md] [--json out.json] [--trace]
        API keys come from the OS keychain, or GROQ_API_KEY / GEMINI_API_KEY (CI)
  thynote models [--provider groq]              list the models a provider offers
`

func runCLI(args []string) int {
	switch args[0] {
	case "report":
		return cmdReport(args[1:])
	case "eval":
		return cmdEval(args[1:])
	case "models":
		return cmdModels(args[1:])
	case pdf.Command: // started by the app itself (internal/pdf)
		return pdf.Worker(strings.Join(args[1:], " "))
	default:
		fmt.Print(usage)
		return 2
	}
}

// cmdReport prints the same report the Insights screen shows, so usage
// data can be scripted, diffed or piped elsewhere.
func cmdReport(args []string) int {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	days := fs.Int("days", 30, "period in days")
	asJSON := fs.Bool("json", false, "print JSON instead of Markdown")
	fs.Parse(args)

	path, err := store.DefaultPath()
	if err != nil {
		return fail(err)
	}
	db, err := store.Open(path)
	if err != nil {
		return fail(err)
	}
	defer db.Close()
	r, err := telemetry.NewReporter(db).Build(context.Background(), *days)
	if err != nil {
		return fail(err)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(r)
	} else {
		fmt.Print(r.Markdown())
	}
	return 0
}

func cmdEval(args []string) int {
	fs := flag.NewFlagSet("eval", flag.ExitOnError)
	providerID := fs.String("provider", "", "run agent evals against this provider (ollama, gemini, groq)")
	model := fs.String("model", "", "model name (defaults to the provider's default)")
	trace := fs.Bool("trace", false, "print the full decision log of failed agent cases")
	traceAll := fs.Bool("trace-all", false, "print the decision log of every agent case (timings, tokens)")
	only := fs.String("only", "", "run only agent cases whose name or category contains this")
	cases := fs.String("cases", "agent", "agent case set: agent (tuned on) or agent_heldout (fresh, for an honest score)")
	pace := fs.Duration("pace", 0, "pause between agent cases (free tiers have rate limits)")
	report := fs.String("report", "", "append a markdown report of every agent case (with replies) to this file")
	think := fs.Bool("think", false, "let local reasoning models (qwen3…) think first")
	numCtx := fs.Int("ctx", 8192, "context window for local models, in tokens")
	profile := fs.String("profile", "", "realistic: run every case on top of a seeded, messy notes profile")
	runs := fs.Int("runs", 1, "run each agent case this many times; a case passes only if every run does")
	jsonOut := fs.String("json", "", "write the agent summary (every case and run) as JSON to this file")
	fs.Parse(args)
	if *trace || *traceAll {
		evals.TraceTo = os.Stdout
	}
	evals.TraceAll = *traceAll
	evals.Only, evals.Pace, evals.Cases = *only, *pace, *cases+".json"
	evals.Profile, evals.Runs = *profile, *runs
	evals.Progress = os.Stderr // live, one line per agent case
	ctx := context.Background()

	failed := false
	for _, run := range []func() (evals.Summary, error){
		evals.TaskExtraction,
		func() (evals.Summary, error) { return evals.CalendarContext(ctx) },
	} {
		sum, err := run()
		if err != nil {
			return fail(err)
		}
		fmt.Print(sum)
		failed = failed || sum.Passed() < len(sum.Results)
	}

	if *providerID != "" {
		cfg := settings.Defaults()
		cfg.LocalThinking, cfg.LocalContext = *think, *numCtx
		// CI has no keychain: take the key from the pipeline's secret env var.
		var keys secrets.Store = secrets.Keyring{}
		if k := os.Getenv(strings.ToUpper(*providerID) + "_API_KEY"); k != "" {
			keys = secrets.Memory{*providerID: k}
		}
		p, err := providers.New(*providerID, cfg, keys)
		if err != nil {
			return fail(err)
		}
		m := *model
		if m == "" {
			m = p.Profile().DefaultModel
		}
		sum, err := evals.Agent(ctx, p, m)
		if err != nil {
			return fail(err)
		}
		fmt.Print(sum)
		if *report != "" {
			f, err := os.OpenFile(*report, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				return fail(err)
			}
			fmt.Fprint(f, sum.Markdown())
			f.Close()
		}
		if *jsonOut != "" {
			b, _ := json.MarshalIndent(sum, "", "  ")
			if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
				return fail(err)
			}
		}
		failed = failed || sum.Passed() < len(sum.Results)
	}
	if failed {
		return 1
	}
	return 0
}

// cmdModels lists the models a provider offers (using the stored API key).
func cmdModels(args []string) int {
	fs := flag.NewFlagSet("models", flag.ExitOnError)
	providerID := fs.String("provider", "ollama", "ollama, gemini or groq")
	fs.Parse(args)
	p, err := providers.New(*providerID, settings.Defaults(), secrets.Keyring{})
	if err != nil {
		return fail(err)
	}
	models, err := p.Models(context.Background())
	if err != nil {
		return fail(err)
	}
	for _, m := range models {
		fmt.Println(m)
	}
	return 0
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "thynote:", err)
	return 1
}

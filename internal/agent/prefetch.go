package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thynote/internal/llm"
	"thynote/internal/textengine"
)

// Searching before the model answers. Small local models sometimes answer
// a question about the user's notes from nothing ("I don't have any
// information about your dentist appointment") instead of searching, and
// Ollama can't be told to call a tool. Systems built on retrieval solve
// this by routing: code decides whether a question needs the user's data
// and fetches it up front. Here the data decides: a search takes
// milliseconds, so it runs first, and when a note clearly matches the
// question, the results go to the model as if it had searched itself. It
// then answers in one call instead of two, and can't skip looking. When
// nothing clearly matches ("what's the capital of Japan?"), nothing is
// added and the model works as before.
//
// Only for local models: for a cloud model, note text leaves the device
// only after the user approves it, so nothing is fetched on its behalf.

// prefetchCoverage is the share of a question's key words a found note
// must hold for the search to count as clearly about it.
const prefetchCoverage = 0.66

// askWords are words of a question that don't say what it's about.
var askWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`please tell know remember find show give say said write wrote written note notes
		whats when's where's who's how's what's thing things something anything stuff look check help need want thanks thank
		quick quickly short brief summary summarise summarize summarized overview recap list everything`) {
		askWords[w] = true
	}
}

// keyTerms are the words of a question that say what it's about.
func keyTerms(question string) []string {
	var out []string
	for _, t := range textengine.Terms(question) {
		if !askWords[t] {
			out = append(out, t)
		}
	}
	return out
}

// prefetchSearch is search_notes' Prefetch: the search for the question,
// if a note clearly matches it.
func prefetchSearch(d Deps, search Tool) func(ctx context.Context, question string) (json.RawMessage, Result, bool) {
	return func(ctx context.Context, question string) (json.RawMessage, Result, bool) {
		if d.Search == nil || d.Notes == nil {
			return nil, Result{}, false
		}
		words, _, timed := timedQuery(question, func(q string) (Span, int, int, bool) { return spanIn(q, clock(), past) })
		terms := keyTerms(words)
		if !timed && len(terms) == 0 {
			return nil, Result{}, false // "hi", "thanks"
		}
		// A question naming a time with nothing else ("what did I write
		// today") is about notes by definition. Anything with words left
		// ("book a table tonight") must match a note like any question.
		if len(terms) > 0 && !notesMatch(ctx, d, terms) {
			return nil, Result{}, false
		}
		// Search for what the question is about, not its filler ("please",
		// "can you tell me"): the time, if any, is in words already.
		query := strings.Join(terms, " ")
		if timed {
			query = question // search_notes reads the time out of it again
		}
		args, _ := json.Marshal(map[string]string{"query": query})
		res, err := search.Run(ctx, args)
		if err != nil || len(res.Refs) == 0 {
			return nil, Result{}, false
		}
		return args, res, true
	}
}

// prefetch runs tools that volunteer to go first (Tool.Prefetch) and adds
// what they found to the conversation, as the model's own tool call and
// its result.
func (r *Runner) prefetch(ctx context.Context, req Request, msgs *[]llm.Message, log *runLog, lim Limits, prov *provenance, out *Outcome) {
	ctx = withBudget(ctx, lim.MaxToolOutput)
	if r.belongsElsewhere(req.Prompt) {
		return
	}
	for _, name := range r.order {
		t := r.tools[name]
		if t.Prefetch == nil {
			continue
		}
		args, res, ok := t.Prefetch(ctx, req.Prompt)
		if !ok {
			continue
		}
		output := truncate(res.Output, lim.MaxToolOutput)
		id := fmt.Sprintf("prefetch_%s", name)
		*msgs = append(*msgs,
			llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: id, Name: name, Args: args}}},
			llm.Message{Role: llm.RoleTool, Content: output, ToolCallID: id, ToolName: name})
		log.add(EvToolResult, map[string]any{"tool": name, "effect": t.Effect, "args": args, "action": t.Describe(ctx, args), "output": output, "prefetched": true})
		out.Refs = mergeRefs(out.Refs, res.Refs)
		if t.Egress {
			prov.saw(res.Output)
		}
		return
	}
}

// withPrefetch lets search_notes go first when a question clearly matches.
func withPrefetch(search Tool, d Deps) Tool {
	search.Prefetch = prefetchSearch(d, search)
	return search
}

// belongsElsewhere reports whether a question names what a tool without a
// Prefetch is for ("what tasks are due soon": list_tasks). Notes found up
// front would then be the wrong answer offered first: notes mentioning
// "due" made small models answer with dates from notes instead of tasks.
// Such questions are left to the model, as they were before prefetching.
func (r *Runner) belongsElsewhere(question string) bool {
	terms := textengine.Terms(question)
	for _, name := range r.order {
		t := r.tools[name]
		if t.Prefetch != nil {
			continue
		}
		for _, w := range t.Covers {
			if textengine.Holds(terms, w) {
				return true
			}
		}
	}
	return false
}

// commonAt is how many notes a lone word may appear in before it says
// nothing about which note a question means ("still", "work").
const commonAt = 5

// notesMatch reports whether a note clearly matches a question's key words:
// the best note holds most of them, and a question of one word uses a word
// few notes use.
func notesMatch(ctx context.Context, d Deps, terms []string) bool {
	hits, err := d.Search.Search(ctx, strings.Join(terms, " "), commonAt)
	if err != nil || len(hits) == 0 {
		return false
	}
	if len(terms) == 1 && len(hits) >= commonAt {
		return false
	}
	n, err := d.Notes.Get(ctx, hits[0].NoteID)
	if err != nil {
		return false
	}
	text := textengine.Terms(n.Title + "\n" + noteText(n))
	held := 0
	for _, t := range terms {
		if textengine.Holds(text, t) {
			held++
		}
	}
	return float64(held) >= prefetchCoverage*float64(len(terms))
}

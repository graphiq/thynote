package localai

// Suggestion is a model worth offering for download. Sizes are the
// default quantized downloads; Tools says whether it can drive the
// assistant's tool use (models without it can only chat).
type Suggestion struct {
	Name  string `json:"name"`
	Use   string `json:"use"` // chat | embed
	Size  string `json:"size"`
	Tools bool   `json:"tools"`
	Note  string `json:"note"`
}

// Catalog is short on purpose: a few good choices per job. Any other
// model name from ollama.com/library can still be typed in.
var Catalog = []Suggestion{
	{Name: "llama3.2", Use: "chat", Size: "2.0 GB", Tools: true, Note: "Small and quick. Fine for chat; unreliable when the assistant has to do things."},
	{Name: "qwen2.5:7b", Use: "chat", Size: "4.7 GB", Tools: true, Note: "Noticeably better at using tools. Wants 8 GB+ of free memory."},
	{Name: "qwen3:8b", Use: "chat", Size: "5.2 GB", Tools: true, Note: "The best local assistant in our tests. Wants a GPU with 8 GB+."},
	{Name: "llama3.1:8b", Use: "chat", Size: "4.9 GB", Tools: true, Note: "Solid all-rounder."},
	{Name: "gemma3:4b", Use: "chat", Size: "3.3 GB", Tools: false, Note: "Good writing, but can't use tools, so it can't search your notes."},
	{Name: "nomic-embed-text", Use: "embed", Size: "274 MB", Tools: false, Note: "Powers semantic search. Fast and small."},
	{Name: "mxbai-embed-large", Use: "embed", Size: "670 MB", Tools: false, Note: "More accurate semantic search, a bit slower."},
}

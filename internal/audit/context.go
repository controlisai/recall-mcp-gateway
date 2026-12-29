package audit

import "time"

// MessageContext represents a single message in a conversation or execution context.
type MessageContext struct {
	Role    string // "user", "assistant", "system", "tool_use", "tool_result", "node_input"
	Content string // text content (may be redacted if signals detected)
	Tokens  int    // approximate token count
	Index   int    // position in conversation (0-indexed) or n/a for DAG
}

// AuditGroup represents a logical grouping of audit entries (e.g., user input session, DAG node, agent step).
type AuditGroup struct {
	ID                  string           // unique identifier: system context hash, turn ID, DAG node ID, agent step ID
	Label               string           // display name: "User input: 'hello'", "Node: query_db", "Step 3: tool_use"
	GroupingType        string           // "conversation_turn", "dag_node", "agent_step"
	Entries             []Entry          // all calls in this group
	Collapsed           bool             // UI state: system/history collapsed by default
	SystemContext       *MessageContext  // nil for n8n, LangChain
	ConversationHistory []MessageContext // nil for n8n, LangChain
	NodeMetadata        *NodeMetadata    // non-nil only for n8n
	AgentMetadata       *AgentMetadata   // non-nil only for LangChain
}

// NodeMetadata holds n8n-specific execution context.
type NodeMetadata struct {
	NodeID      string // n8n node identifier
	ExecutionID string // n8n workflow execution ID
	PreviousNode string // n8n previous node name
	NodeLabel   string // n8n node display name
}

// AgentMetadata holds LangChain-specific execution context.
type AgentMetadata struct {
	AgentID      string // LangChain agent identifier
	StepID       string // agent step or iteration ID
	IterationNum int    // which iteration this step belongs to
	MemoryState  string // serialized agent memory (optional)
}

// AuditContextProvider abstracts framework-specific logic for extracting context, detecting current input, and grouping entries.
type AuditContextProvider interface {
	// Framework returns the framework name ("anthropic", "openai", "ollama", "n8n", "langchain").
	Framework() string

	// DetectCurrentInput extracts the current user input from a raw request.
	// Returns the message context representing fresh user input.
	DetectCurrentInput(rawRequest []byte) (*MessageContext, error)

	// ParseContext parses raw request/response into framework-specific ExecutionContext.
	ParseContext(request, response []byte) (*ExecutionContext, error)

	// GroupEntries groups audit entries by logical unit (conversation turn, DAG node, agent step).
	GroupEntries(entries []Entry) []AuditGroup

	// IsRetryCall detects if currEntry is a retry of prevEntry (same input, different attempt).
	IsRetryCall(prevEntry, currEntry *Entry) bool
}

// ExecutionContext holds framework-specific context data for an audit entry.
type ExecutionContext struct {
	Framework       string           // "anthropic", "openai", "ollama", "n8n", "langchain"
	GroupingType    string           // "conversation_turn", "dag_node", "agent_step"
	ContextID       string           // system hash, turn ID, DAG node, agent step
	CurrentInput    *MessageContext  // fresh user input (non-nil for all frameworks)
	SystemContext   *MessageContext  // nil for n8n, LangChain
	ConversationHistory []MessageContext // nil for n8n, LangChain
	NodeMetadata    *NodeMetadata    // non-nil for n8n
	AgentMetadata   *AgentMetadata   // non-nil for LangChain
	IsInternal      bool             // true if internal retry/cache check/optimization
	InternalReason  string           // "retry", "cache_optimization", "refinement"
}

// SearchFilter extends the existing SearchFilter with framework support.
type FrameworkSearchFilter struct {
	Tool       string
	AgentID    string
	Decision   string
	Server     string
	Outcome    string
	Framework  string    // new: filter by framework
	ContextID  string    // new: group by context
	From       time.Time
	To         time.Time
	Limit      int
}

// PaginationCursor encodes position for merged cursor-based pagination across multiple sources.
type PaginationCursor struct {
	Timestamp   time.Time      `json:"timestamp"`
	Source      string         `json:"source"`      // legacy: single source, kept for backward compat
	Offset      int            `json:"offset"`      // legacy: position within single source
	TotalOffset int            `json:"totalOffset"` // global position for counting
	// Multi-source tracking (new, for framework consolidation)
	Sources     map[string]int `json:"sources,omitempty"` // "claude-code" -> offset, "calls" -> offset
}

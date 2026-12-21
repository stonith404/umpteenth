// Package runner executes one run: sandbox lifecycle, agent loop, events and results
// It depends only on small interfaces, so it knows nothing about the modules that feed it
package runner

import (
	"context"
	"encoding/json"

	"github.com/stonith404/umpteenth/backend/internal/agent"
	"github.com/stonith404/umpteenth/backend/internal/events"
	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/playbook"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

// Run statuses
const (
	StatusQueued       = "queued"
	StatusProvisioning = "provisioning"
	StatusRunning      = "running"
	StatusVerifying    = "verifying"
	StatusSucceeded    = "succeeded"
	StatusFailed       = "failed"
	StatusCancelled    = "cancelled"
	StatusTimedOut     = "timed_out"
	StatusSkipped      = "skipped"
)

// Run modes
const (
	ModeExplore  = "explore"
	ModeAssisted = "assisted"
	ModeScripted = "scripted"
)

// Demotion causes, which say why a graduated job runs as Assisted again until it graduates once more
const (
	DemotedFellBack   = "fell_back"
	DemotedHandedOver = "handed_over"
)

// IsTerminal reports whether a run status is final
func IsTerminal(status string) bool {
	switch status {
	case StatusSucceeded, StatusFailed, StatusCancelled, StatusTimedOut, StatusSkipped:
		return true
	}
	return false
}

// Run is the run row as the runner needs it
type Run struct {
	ID              string
	WorkspaceID     string
	JobID           string
	Status          string
	Mode            string
	Trigger         string
	Input           json.RawMessage
	Instructions    string
	PlaybookVersion int64
}

// Limits are the effective limits of a run
type Limits struct {
	TimeoutSeconds int
	MaxTurns       int
	// MaxCost is in micro-USD
	MaxCost  int64
	CPUs     float64
	MemoryMB int
}

// ToolkitScript is one playbook script, injected into /ump/toolkit and offered to the agent as a tool
type ToolkitScript struct {
	Name        string
	Content     string
	Description string
	// Args maps argument names to their ump:args types
	Args        map[string]string
	SideEffects bool
}

// ToolkitUsage counts how one toolkit script did in a run
type ToolkitUsage struct {
	Calls    int
	Failures int
}

// JobConfig is everything about the job a run needs, resolved by the jobs module
type JobConfig struct {
	ID              string
	Instruction     string
	SuccessCriteria []string
	Outputs         []string
	// OutputNames are the names of the outputs the job defines, which a scripted run must report
	OutputNames []string
	// Inputs describe the inputs the job declares, and InputNames are their names, which a main script reads from /ump/input.json
	Inputs     []string
	InputNames []string
	// SideEffects lists what the job changes outside the sandbox, which a shadow run must never repeat
	SideEffects []string
	// ModelID is the job's model or the workspace default, empty when none is configured
	ModelID string
	// Effort is the reasoning effort level of the model, empty for the provider's default
	Effort llm.Effort
	// UtilityModelID verifies results and answers ump llm, and ReflectionModelID learns from runs, each resolved like ModelID with the job's agent model as their last fallback
	UtilityModelID    string
	UtilityEffort     llm.Effort
	ReflectionModelID string
	ReflectionEffort  llm.Effort
	BaseImage         string
	Network           sandbox.NetworkPolicy
	// AllowedDomains are what an allow-list job may reach, and AllowPrivateNetwork lets a job reach private ranges such as the LAN
	AllowedDomains      []string
	AllowPrivateNetwork bool
	RunAsRoot           bool
	// Mounts are the host folders from the sandbox configuration, checked against it again when the sandbox is created
	Mounts []sandbox.Mount
	// SelfImprove turns on reflection after every run
	SelfImprove bool
	// Graduate lets reflection turn the job into a main script that runs without the agent
	Graduate bool
	// InstructionChangedAt is when the instruction last changed, until a reflection saw the new one
	InstructionChangedAt *int64
	Limits               Limits
	Timezone             string
	// DailySpendLimit is the workspace cap in micro-USD, zero means none
	DailySpendLimit int64
	// Env holds the job's secrets mapped to environment variable names
	Env map[string]string

	PlaybookRendered string
	PlaybookMarkdown string
	Setup            string
	// Main and Verify make the job scripted once it graduated
	Main           string
	Verify         playbook.Verify
	Dockerfile     string
	DockerfileHash string
	Toolkit        []ToolkitScript
	// Skills are the agent skills attached to the job, sorted by name so the prompt stays byte-stable
	Skills []Skill
}

// Skill is an agent skill attached to a job, whose files the runner copies to /ump/skills/<name>
type Skill struct {
	ID          string
	Name        string
	Description string
	// Size is the unpacked size in bytes, which bounds what one run copies into its sandbox
	Size int64
}

// SkillFiles reads a skill's files, with paths relative to the skill folder
type SkillFiles interface {
	SkillFiles(ctx context.Context, workspaceID string, skill Skill) ([]sandbox.File, error)
}

// Model is a resolved model
type Model struct {
	ID    string
	Name  string
	Price llm.Price
	Caps  llm.Caps
}

// SandboxRecord is stored on the run once the sandbox exists
type SandboxRecord struct {
	Adapter     string
	SandboxID   string
	Isolation   string
	ImageRef    string
	ImageID     string
	ModelID     string
	MsProvision int64
}

// Final is the result written to the run row
type Final struct {
	Status     string
	Summary    string
	Outputs    json.RawMessage
	Error      string
	Usage      llm.Usage
	Cost       int64
	Turns      int
	MsLLM      int64
	MsTools    int64
	MsTotal    int64
	Reflection string
	// Toolkit counts the toolkit tool calls of the run by script name
	Toolkit map[string]ToolkitUsage
	// FellBack is set when the run's main script failed and an agent finished the job
	FellBack bool
	// HandedOver is set when the run's main script handed a case it can't handle to the agent with ump handover
	HandedOver bool
	// MainRan is set once a scripted run started its main script, which makes a run without agent turns worth learning from
	MainRan bool
	// SetupFailed is set when the playbook's setup script exited non-zero, which reflection can repair
	SetupFailed bool
	// VerifyCost is what the utility model's verification of a scripted run cost, in micro-USD
	VerifyCost int64
	// VerifyTokens is the input and output tokens of that verification
	VerifyTokens int64
	// SelfImprove tells whether the job learns from its runs automatically
	SelfImprove bool
	// InstructionChanged is set while no reflection saw the job's changed instruction, which the playbook written before it may not follow
	InstructionChanged bool
}

// Reflection states of a run
const (
	ReflectionSkipped = "skipped"
	ReflectionPending = "pending"
)

// ReflectionWanted decides whether a finished run is worth learning from
func ReflectionWanted(run Run, final Final) bool {
	if !final.SelfImprove {
		return false
	}
	switch final.Status {
	case StatusSucceeded, StatusFailed, StatusTimedOut:
	default:
		return false
	}

	// A run that ended before the agent or its main script started has nothing to learn from, unless the playbook's own setup script broke it
	if final.Turns == 0 && !final.FellBack && !final.MainRan && !final.SetupFailed {
		return false
	}

	// A successful scripted run costs nothing extra, since reflection has nothing to add, while a fallback means main needs repair
	// After a handover the agent's work on the case main left it can teach the agent for the next one
	// A changed instruction gets one reflection, which brings a playbook written for the old one in line
	return run.Mode != ModeScripted || final.FellBack || final.HandedOver || final.Status != StatusSucceeded || final.InstructionChanged
}

// RunStore reads and updates run rows
type RunStore interface {
	Load(ctx context.Context, runID string) (Run, error)
	// Claim moves a queued run to provisioning on this replica; it returns false when the run is not queued anymore
	Claim(ctx context.Context, runID, hostID string) (bool, error)
	SetStatus(ctx context.Context, runID, status string) error
	SetSandbox(ctx context.Context, runID string, rec SandboxRecord) error
	SetBrokerToken(ctx context.Context, runID, tokenHash string) error
	// SetFellBack records that the run's main script failed and an agent took over
	SetFellBack(ctx context.Context, runID string) error
	// SetHandedOver records that the run's main script handed a case to the agent
	SetHandedOver(ctx context.Context, runID string) error
	// Heartbeat records that the run is alive and reports whether a cancel was requested
	Heartbeat(ctx context.Context, runID string) (bool, error)
	// Finish writes the final result; it returns false when the run already had a final status
	Finish(ctx context.Context, runID string, final Final) (bool, error)
	SpentSince(ctx context.Context, workspaceID string, since int64) (int64, error)
}

// JobLoader resolves the job configuration for a run
type JobLoader interface {
	LoadForRun(ctx context.Context, workspaceID, jobID string, playbookVersion int64) (JobConfig, error)
}

// ModelResolver turns a model ID into a ready provider
type ModelResolver interface {
	Resolve(ctx context.Context, workspaceID, modelID string) (llm.Provider, Model, error)
}

// JobState is one job's persistent state, which ump state list also reads whole
type JobState interface {
	agent.StateStore
	List(ctx context.Context) (map[string]string, error)
}

// StateStores gives the agent access to one job's persistent state
type StateStores interface {
	ForJob(jobID string) JobState
}

// Limits of one job's persistent state, which the job's store and a shadow run's copy of it both enforce
const (
	// MaxStateKeys bounds how many keys one job's state can hold
	MaxStateKeys = 1000
	// MaxStateBytes bounds the combined size of a job's keys and values, since ump state list reads all of them into the control plane's memory at once
	MaxStateBytes = 16 << 20
	// MaxJobSkills and MaxJobSkillsBytes bound what one run copies into its sandbox, which the sandbox adapters hold in memory
	MaxJobSkills      = 20
	MaxJobSkillsBytes = 64 << 20
)

// ImageResolver returns the image for a run, waiting for a build of the job's Dockerfile if needed
type ImageResolver interface {
	ResolveImage(ctx context.Context, job JobConfig, onWait func()) (ref string, imageID string, err error)
}

// ToolProvider adds tools for a run, such as the job's MCP servers
type ToolProvider interface {
	// ToolsForRun prepares the run's tools without connecting anything, since a main script may never need them
	ToolsForRun(ctx context.Context, rc RunContext) (RunTools, error)
}

// RunTools are one provider's tools for one run, whose servers connect on first use under the context ToolsForRun got
type RunTools interface {
	// Connect connects the named server, or every server when server is empty, unless that happened before, and returns every tool connected so far
	// A server that fails to connect is reported on the run's timeline once and not tried again
	Connect(server string) []agent.Tool
	// Unavailable returns why the named server has no tools, once connecting it failed or it was skipped
	Unavailable(server string) (reason string, ok bool)
	// Close ends the run's connections, and Connect connects nothing after it
	Close()
}

// RunContext is what a ToolProvider or broker needs to know about a live run
type RunContext struct {
	Run     Run
	Job     JobConfig
	Sandbox sandbox.Sandbox
	Emit    func(e events.Event)
}

// Notifier is told about finished runs, so the job actor can release its concurrency slot
type Notifier interface {
	RunFinished(ctx context.Context, run Run, final Final)
}

// CancelWaiter blocks until a cancel is requested for the run, from any replica
type CancelWaiter interface {
	WaitCancel(ctx context.Context, runID string) error
}

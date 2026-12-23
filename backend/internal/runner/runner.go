package runner

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stonith404/umpteenth/backend/internal/agent"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/events"
	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/playbook"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/storage"
	"github.com/stonith404/umpteenth/backend/internal/utils/crypto"
)

const (
	heartbeatInterval  = 15 * time.Second
	maxArtifactsBytes  = 50 << 20
	maxCandidatesBytes = 1 << 20
	// maxCollectedEntries bounds the files and folders kept of a sandbox directory, since empty ones take up no room in the size limits but still a place in the storage each
	maxCollectedEntries = 1000
	defaultCmdTimeout   = 120 * time.Second
	maxCmdTimeout       = 600 * time.Second
	// collectTimeout bounds collecting a finished run's files, since the run keeps heartbeating meanwhile and a hung sandbox must not hold it open forever
	collectTimeout = 2 * time.Minute
)

// Deps are the collaborators of the runner, all of which are required
type Deps struct {
	DB      *database.DB
	Runs    RunStore
	Jobs    JobLoader
	Models  ModelResolver
	State   StateStores
	Adapter sandbox.Adapter
	Images  ImageResolver
	Tools   []ToolProvider
	// Skills reads the files of a job's skills, nil only in tests that attach none
	Skills   SkillFiles
	Notifier Notifier
	Cancel   CancelWaiter
	Live     *Registry
	Bus      events.Bus
	Storage  storage.FileStorage
	HostID   string
	// CACertificates are PEM certificates every sandbox trusts next to its image's own, empty for none
	CACertificates []byte
}

// Runner executes runs delivered by the runs taskpool
type Runner struct {
	d Deps
}

func New(d Deps) *Runner {
	return &Runner{d: d}
}

// Execute runs one run to completion
// It is safe against redelivery: only a queued run is ever executed, and a run found mid-flight is failed, never re-executed
func (r *Runner) Execute(ctx context.Context, runID string) error {
	run, err := r.d.Runs.Load(ctx, runID)
	if database.IsNotFound(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("failed to load run: %w", err)
	}

	rec := events.NewRecorder(r.d.DB, r.d.Bus, r.d.Storage, run.ID)
	switch {
	case run.Status == StatusQueued:
	case IsTerminal(run.Status):
		return nil
	default:
		// A redelivered task for a run that was already in flight means its replica died: fail it rather than repeat side effects
		final := Final{Status: StatusFailed, Error: "interrupted: the replica executing this run stopped"}
		rec.Emit(ctx, events.Event{Type: events.TypeRunStatus, Payload: map[string]any{"status": final.Status, "error": final.Error}})
		r.finish(ctx, run, final)
		return nil
	}

	claimed, err := r.d.Runs.Claim(ctx, runID, r.d.HostID)
	if err != nil {
		return fmt.Errorf("failed to claim run: %w", err)
	}
	if !claimed {
		return nil
	}

	started := time.Now()
	r.publishStatus(ctx, run, StatusProvisioning)

	// A cancel can arrive through the heartbeat flag or a Francis signal, whichever replica received the request
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// Heartbeats outlive a cancel and last until the result is recorded, since collecting outputs and destroying the sandbox still take time and a silent run gets failed as interrupted
	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	defer stopHeartbeat()
	go r.heartbeat(heartbeatCtx, run.ID, cancel)
	go func() {
		if err := r.d.Cancel.WaitCancel(runCtx, run.ID); err == nil {
			cancel(errCancelled)
		}
	}()

	// A requested cancel ends a run that didn't succeed as cancelled, whatever failed on its way out
	final := r.execute(runCtx, run, rec)
	if errors.Is(context.Cause(runCtx), errCancelled) && final.Status != StatusSucceeded {
		final.Status, final.Error = StatusCancelled, "Cancelled"
	}
	final.MsTotal = time.Since(started).Milliseconds()

	// Whether reflection follows is stored with the final status, so nobody sees a finished run that looks like it won't be learned from
	if ReflectionWanted(run, final) {
		final.Reflection = ReflectionPending
	}

	rec.Emit(ctx, events.Event{Type: events.TypeRunStatus, Payload: map[string]any{"status": final.Status, "error": final.Error}})
	r.finish(ctx, run, final)
	return nil
}

// errCancelled is the cause of a run's context when someone asked to cancel the run
var errCancelled = errors.New("run cancelled")

// stopped is the result of a run whose context ended before the run did
func stopped(ctx context.Context) Final {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Final{Status: StatusTimedOut, Error: "the run exceeded its time limit"}
	}
	return Final{Status: StatusCancelled, Error: "run was stopped"}
}

// execute does the actual work and always returns a final result
func (r *Runner) execute(ctx context.Context, run Run, rec *events.Recorder) Final {
	// The job is loaded below, and a failure after that still knows whether the job learns from it
	var job JobConfig
	fail := func(format string, args ...any) Final {
		final := Final{Status: StatusFailed, Error: fmt.Sprintf(format, args...), SelfImprove: job.SelfImprove}

		// A step that failed because the run was stopped or ran out of time ends the run that way, before it did anything to learn from
		if ctx.Err() != nil {
			final = stopped(ctx)
		}
		rec.Emit(ctx, events.Event{Type: events.TypeError, Payload: map[string]any{"message": final.Error}})
		return final
	}

	provisionStart := time.Now()
	rec.Emit(ctx, events.Event{Type: events.TypeRunStatus, Payload: map[string]any{"status": StatusProvisioning}})

	// Resolve the job, its limits and its model
	job, err := r.d.Jobs.LoadForRun(ctx, run.WorkspaceID, run.JobID, run.PlaybookVersion)
	if err != nil {
		return fail("Failed to load the job: %v", err)
	}
	if job.ModelID == "" {
		return fail("No model is configured. Pick a model for the job or set a default agent model in Settings.")
	}
	provider, model, err := r.d.Models.Resolve(ctx, run.WorkspaceID, job.ModelID)
	if err != nil {
		return fail("Failed to load the model: %v", err)
	}

	// The workspace daily spend cap is checked before any sandbox or model cost is incurred
	if job.DailySpendLimit > 0 {
		spent, err := r.d.Runs.SpentSince(ctx, run.WorkspaceID, startOfDay(time.Now()))
		if err != nil {
			return fail("Failed to check the daily spend limit: %v", err)
		}
		if spent >= job.DailySpendLimit {
			return fail("The workspace reached its daily spend limit of $%.2f", float64(job.DailySpendLimit)/1e6)
		}
	}

	// The whole run has a wall-clock limit, which also bounds the time spent waiting for an image
	deadline := time.Now().Add(time.Duration(job.Limits.TimeoutSeconds) * time.Second)
	ctx, cancelDeadline := context.WithDeadline(ctx, deadline)
	defer cancelDeadline()

	// Resolve the image, waiting for a Dockerfile build when the job has one
	waitSpan := events.StartSpan()
	waited := false
	imageRef, imageID, err := r.d.Images.ResolveImage(ctx, job, func() {
		waited = true
		rec.Emit(ctx, events.Event{Type: events.TypeImageWait, SpanID: waitSpan.ID, Payload: map[string]any{"message": "Waiting for the job image to build"}})
	})
	if waited {
		rec.Emit(ctx, events.Event{Type: events.TypeImageWait, SpanID: waitSpan.ID, Ms: waitSpan.Elapsed(), Payload: map[string]any{"done": err == nil}})
	}
	if err != nil {
		return fail("Environment build failed: %v", err)
	}

	// Each run gets a broker token that is only valid while the run is live
	brokerToken := crypto.RandomToken(32)
	err = r.d.Runs.SetBrokerToken(ctx, run.ID, crypto.HashToken(brokerToken))
	if err != nil {
		return fail("Failed to create the broker token: %v", err)
	}

	// Create the sandbox
	agentUser := sandbox.UserAgent
	if job.RunAsRoot {
		agentUser = sandbox.UserRoot
	}
	createSpan := events.StartSpan()
	sb, err := r.createSandbox(ctx, sandbox.Spec{
		RunID:       run.ID,
		JobID:       run.JobID,
		WorkspaceID: run.WorkspaceID,
		Image:       imageRef,
		Resources:   sandbox.Resources{CPUs: job.Limits.CPUs, MemoryMB: job.Limits.MemoryMB},
		Network:     job.Network,
		Env:         job.Env,
		AgentUser:   agentUser,
		Mounts:      job.Mounts,
		Broker:      sandbox.BrokerAccess{Token: brokerToken},
		TTL:         time.Duration(job.Limits.TimeoutSeconds)*time.Second + 5*time.Minute,
	})
	if err != nil {
		return fail("Failed to create the sandbox: %v", err)
	}

	// The sandbox is always destroyed, with a fresh context because the run's may be canceled
	defer func() {
		destroyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
		defer cancel()
		span := events.StartSpan()
		err := r.d.Adapter.Destroy(destroyCtx, sb.ID())
		if err != nil {
			slog.WarnContext(destroyCtx, "Failed to destroy sandbox", slog.String("run", run.ID), slog.Any("error", err))
		}
		rec.Emit(destroyCtx, events.Event{Type: events.TypeSandboxDestroy, SpanID: span.ID, Ms: span.Elapsed(), Payload: map[string]any{"sandboxId": sb.ID()}})
	}()

	info, _ := r.d.Adapter.Check(ctx)
	rec.Emit(ctx, events.Event{Type: events.TypeSandboxCreate, SpanID: createSpan.ID, Ms: createSpan.Elapsed(), Payload: map[string]any{
		"sandboxId": sb.ID(), "image": imageRef, "adapter": r.d.Adapter.Type(), "isolation": info.Isolation,
	}})
	err = r.d.Runs.SetSandbox(ctx, run.ID, SandboxRecord{
		Adapter: r.d.Adapter.Type(), SandboxID: sb.ID(), Isolation: string(info.Isolation),
		ImageRef: imageRef, ImageID: imageID, ModelID: model.ID, MsProvision: time.Since(provisionStart).Milliseconds(),
	})
	if err != nil {
		slog.WarnContext(ctx, "Failed to record the run's sandbox", slog.String("run", run.ID), slog.Any("error", err))
	}

	// The sandbox may use the egress proxy from its first command on, the setup script included
	live := &LiveRun{Run: run, Job: job, Recorder: rec, Provider: provider, Model: model}
	revokeProxy := r.d.Live.GrantProxy(brokerToken, runGrant(live))
	defer revokeProxy()

	// Inject the run input, the playbook, the toolkit and the job's skills
	err = r.injectFiles(ctx, sb, run, job)
	if err != nil {
		return fail("Failed to prepare the sandbox: %v", err)
	}
	if len(job.Skills) > 0 {
		rec.Emit(ctx, events.Event{Type: events.TypeLog, Payload: map[string]any{"message": skillsMessage(job.Skills)}})
	}

	// Run the playbook setup script, for cheap per-run preparation
	if strings.TrimSpace(job.Setup) != "" {
		span := events.StartSpan()
		exitCode, setupOut, err := runSetup(ctx, sb, job, agentUser)
		rec.Emit(ctx, events.Event{Type: events.TypeSandboxSetup, SpanID: span.ID, Ms: span.Elapsed(), Payload: map[string]any{"exitCode": exitCode, "output": setupOut}})
		if err != nil {
			return fail("The setup script could not run: %v", err)
		}
		if exitCode != 0 {
			final := fail("The setup script failed with exit code %d", exitCode)
			final.SetupFailed = true
			return final
		}
	}

	// Make the run reachable for the broker on this replica
	r.attachUtilityModel(ctx, live)
	r.d.Live.Register(run.ID, live)
	defer r.d.Live.Unregister(run.ID)

	// Collect the tools: built-ins, job state, and anything providers such as MCP add
	obs := newTimelineObserver(ctx, rec)
	sbTools := &agent.SandboxTools{Sandbox: sb, User: agentUser, Env: job.Env, DefaultTimeout: defaultCmdTimeout, MaxTimeout: maxCmdTimeout, Sink: obs.ToolOutput}
	tools := append(sbTools.Tools(), agent.StateTools(r.d.State.ForJob(run.JobID))...)
	tools = append(tools, agent.RememberTool(), agent.FinishTool())
	usage := &toolkitCounter{}
	tools = append(tools, toolkitTools(ctx, run, job, sbTools, usage)...)

	// Providers' tools connect on first use, since an agent needs them before its first turn while a main script may never call them
	rc := RunContext{Run: run, Job: job, Sandbox: sb, Emit: func(e events.Event) { rec.Emit(ctx, e) }}
	var sources []RunTools
	for _, tp := range r.d.Tools {
		set, err := tp.ToolsForRun(ctx, rc)
		if err != nil {
			return fail("Failed to prepare tools: %v", err)
		}
		defer set.Close()
		sources = append(sources, set)
	}
	live.SetToolSources(sources)

	// A scripted run connects its MCP servers when main first calls ump mcp, or when an agent takes over
	scripted := run.Mode == ModeScripted && strings.TrimSpace(job.Main) != ""
	if !scripted {
		tools = append(tools, live.ConnectTools("")...)
	}

	err = r.d.Runs.SetStatus(ctx, run.ID, StatusRunning)
	if err != nil {
		return fail("Failed to start the run: %v", err)
	}
	r.publishStatus(ctx, run, StatusRunning)
	rec.Emit(ctx, events.Event{Type: events.TypeRunStatus, Payload: map[string]any{"status": StatusRunning}})

	// A graduated job runs its main script and only calls on the agent when the script fails
	sess := &session{
		run: run, job: job, sb: sb, rec: rec, live: live, obs: obs, sbTools: sbTools,
		tools: tools, usage: usage, provider: provider, model: model, deadline: deadline,
	}
	var final Final
	if scripted {
		final = r.runScripted(ctx, sess)
		final.MainRan = true
	} else {
		final = r.runAgent(ctx, sess, "")
	}

	// Collect artifacts even from stopped or failed runs, since partial outputs help debugging
	// Candidate scripts are kept for reflection, which runs after the sandbox is gone
	collectCtx, cancelCollect := context.WithTimeout(context.WithoutCancel(ctx), collectTimeout)
	defer cancelCollect()
	r.collectArtifacts(collectCtx, sb, run, rec)
	r.collectCandidates(collectCtx, sb, run)
	final.SelfImprove = job.SelfImprove
	final.InstructionChanged = job.InstructionChangedAt != nil
	return final
}

// session is everything one executing run has set up, shared by the scripted and the agent path
type session struct {
	run      Run
	job      JobConfig
	sb       sandbox.Sandbox
	rec      *events.Recorder
	live     *LiveRun
	obs      *timelineObserver
	sbTools  *agent.SandboxTools
	tools    []agent.Tool
	usage    *toolkitCounter
	provider llm.Provider
	model    Model
	deadline time.Time
}

// runAgent drives the agent loop, starting from a resume brief when it takes over from a failed main script
func (r *Runner) runAgent(ctx context.Context, s *session, resume string) Final {
	// The agent sees the job's state up front, so it finds what earlier runs saved without guessing keys, and a run without it still works
	state, err := r.d.State.ForJob(s.run.JobID).List(ctx)
	if err != nil {
		state = nil
	} else if state == nil {
		state = map[string]string{}
	}

	outcome := agent.Run(ctx, agent.Config{
		Provider: s.provider,
		Model:    s.model.Name,
		Price:    s.model.Price,
		System: agent.SystemBlocks(agent.PromptInput{
			Instruction:        s.job.Instruction,
			SuccessCriteria:    s.job.SuccessCriteria,
			Outputs:            s.job.Outputs,
			Skills:             promptSkills(s.job.Skills),
			Playbook:           s.job.PlaybookRendered,
			InstructionChanged: s.job.InstructionChangedAt != nil,
			Limits:             promptLimits(s.job.Limits),
			RunAsRoot:          s.job.RunAsRoot,
			Mounts:             s.job.Mounts,
		}),
		Tools: s.tools,
		Budget: agent.Budget{MaxTurns: s.job.Limits.MaxTurns, MaxCost: s.job.Limits.MaxCost, Deadline: s.deadline, ExtraCost: func() int64 {
			_, cost := s.live.Spend()
			return cost
		}},
		Effort:        s.job.Effort,
		Observer:      costObserver{Observer: s.obs, live: s.live},
		ContextWindow: s.model.Caps.Context,
	}, []llm.Message{agent.RunContext{
		Trigger:      s.run.Trigger,
		Time:         time.Now(),
		Timezone:     s.job.Timezone,
		Input:        s.run.Input,
		Instructions: s.run.Instructions,
		Resume:       resume,
		Deadline:     s.deadline,
		State:        state,
	}.UserMessage()})

	final := Final{
		Status:  string(outcome.Status),
		Error:   outcome.Reason,
		Usage:   outcome.Usage,
		Cost:    outcome.Cost,
		Turns:   outcome.Turns,
		MsLLM:   outcome.LLMTime.Milliseconds(),
		MsTools: outcome.ToolTime.Milliseconds(),
		Toolkit: s.usage.all(),
	}

	// Broker LLM calls from ump llm count towards the run's cost
	brokerUsage, brokerCost := s.live.FinalSpend()
	final.Usage = final.Usage.Add(brokerUsage)
	final.Cost += brokerCost

	outputs := map[string]any{}
	for k, v := range s.live.Outputs() {
		outputs[k] = v
	}
	if outcome.Finish != nil {
		final.Summary = outcome.Finish.Summary
		maps.Copy(outputs, outcome.Finish.Outputs)
		s.rec.Emit(ctx, events.Event{Type: events.TypeFinish, Payload: outcome.Finish})
	}
	if len(outputs) > 0 {
		final.Outputs, _ = json.Marshal(outputs)
	}
	if reason := s.live.Failure(); reason != "" && final.Status == StatusSucceeded {
		final.Status, final.Error = StatusFailed, reason
	}
	if final.Status != StatusSucceeded && final.Error != "" {
		s.rec.Emit(ctx, events.Event{Type: events.TypeError, Payload: map[string]any{"message": final.Error}})
	}
	return final
}

// createSandbox creates a run's sandbox and has it trust the extra CA certificates before any of the job's commands run
func (r *Runner) createSandbox(ctx context.Context, spec sandbox.Spec) (sandbox.Sandbox, error) {
	spec.CACertificates = len(r.d.CACertificates) > 0
	sb, err := r.d.Adapter.Create(ctx, spec)
	if err != nil || !spec.CACertificates {
		return sb, err
	}

	// The caller only destroys a sandbox it got, so one that can't trust the certificates goes here
	if err := sandbox.TrustCACertificates(ctx, sb, r.d.CACertificates); err != nil {
		destroyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
		defer cancel()
		if destroyErr := r.d.Adapter.Destroy(destroyCtx, sb.ID()); destroyErr != nil {
			slog.WarnContext(destroyCtx, "Failed to destroy a sandbox that could not trust the CA certificates", slog.String("sandbox", sb.ID()), slog.Any("error", destroyErr))
		}
		return nil, err
	}
	return sb, nil
}

// injectFiles writes the run input, the playbook and the toolkit into the sandbox
func (r *Runner) injectFiles(ctx context.Context, sb sandbox.Sandbox, run Run, job JobConfig) error {
	input := run.Input
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	files := []sandbox.File{
		{Path: "/ump/input.json", Mode: 0o644, Owner: sandbox.UserAgent, Content: input},
		{Path: "/ump/PLAYBOOK.md", Mode: 0o644, Owner: sandbox.UserAgent, Content: []byte(job.PlaybookMarkdown)},
		{Path: "/ump/outputs/.keep", Mode: 0o644, Owner: sandbox.UserAgent},
		{Path: "/ump/candidates/.keep", Mode: 0o644, Owner: sandbox.UserAgent},
		{Path: "/ump/logs/.keep", Mode: 0o644, Owner: sandbox.UserAgent},
	}
	// A graduated job's main script, which the agent can also read when it takes over from it
	if strings.TrimSpace(job.Main) != "" {
		files = append(files, sandbox.File{Path: mainPath, Mode: 0o755, Owner: sandbox.UserAgent, Content: []byte(job.Main)})
	}
	for _, s := range job.Toolkit {
		// Names are validated when a playbook is saved, but a name that could escape /ump/toolkit must never reach the sandbox
		if !playbook.ValidScriptName(s.Name) {
			slog.WarnContext(ctx, "Skipping a toolkit script with an invalid name", slog.String("run", run.ID), slog.String("name", s.Name))
			continue
		}
		files = append(files, sandbox.File{Path: path.Join("/ump/toolkit", s.Name), Mode: 0o755, Owner: sandbox.UserAgent, Content: []byte(s.Content)})
	}
	err := sb.PutFiles(ctx, files)
	if err != nil {
		return err
	}
	return r.injectSkills(ctx, sb, run, job)
}

// injectSkills copies each of the job's skills to /ump/skills/<name>, owned by root so the agent can read and run them but not change them
// Each skill is copied on its own, since the adapters hold everything one PutFiles call writes in memory
func (r *Runner) injectSkills(ctx context.Context, sb sandbox.Sandbox, run Run, job JobConfig) error {
	if len(job.Skills) == 0 {
		return nil
	}
	if r.d.Skills == nil {
		return errors.New("skills are not available")
	}

	// The limits are checked when skills are attached, but a skill replaced since then may have grown
	var total int64
	for _, s := range job.Skills {
		total += s.Size
	}
	if len(job.Skills) > MaxJobSkills || total > MaxJobSkillsBytes {
		return fmt.Errorf("the job's skills exceed the limit of %d skills and %d MiB", MaxJobSkills, MaxJobSkillsBytes>>20)
	}

	for _, s := range job.Skills {
		// Names are validated on upload, but a name that could escape /ump/skills must never reach the sandbox
		if !validSkillName(s.Name) {
			return fmt.Errorf("skill %q has an invalid name", s.Name)
		}
		files, err := r.d.Skills.SkillFiles(ctx, run.WorkspaceID, s)
		if err != nil {
			return fmt.Errorf("failed to read skill %s: %w", s.Name, err)
		}
		for i := range files {
			if !fs.ValidPath(files[i].Path) {
				return fmt.Errorf("skill %s has the invalid path %q", s.Name, files[i].Path)
			}
			files[i].Path = path.Join(skillsDir, s.Name, files[i].Path)
			files[i].Owner = sandbox.UserRoot
		}
		if err := sb.PutFiles(ctx, files); err != nil {
			return fmt.Errorf("failed to copy skill %s: %w", s.Name, err)
		}
	}
	return nil
}

// promptSkills lists the job's skills for the system prompt, pointing at their SKILL.md in the sandbox
func promptSkills(skills []Skill) []agent.PromptSkill {
	out := make([]agent.PromptSkill, len(skills))
	for i, s := range skills {
		out[i] = agent.PromptSkill{Name: s.Name, Description: s.Description, Path: path.Join(skillsDir, s.Name, "SKILL.md")}
	}
	return out
}

// promptLimits states the job's effective limits in the agent's prompt
func promptLimits(l Limits) agent.PromptLimits {
	return agent.PromptLimits{Timeout: time.Duration(l.TimeoutSeconds) * time.Second, MaxTurns: l.MaxTurns, MaxCost: l.MaxCost, CPUs: l.CPUs, MemoryMB: l.MemoryMB}
}

// validSkillName reports whether a skill name is a single safe path element
func validSkillName(name string) bool {
	return name != "" && fs.ValidPath(name) && !strings.Contains(name, "/")
}

// skillsMessage is the timeline note naming the skills a run got
func skillsMessage(skills []Skill) string {
	names := make([]string, len(skills))
	for i, s := range skills {
		names[i] = s.Name
	}
	if len(names) == 1 {
		return "Added the skill " + names[0]
	}
	return fmt.Sprintf("Added %d skills: %s", len(names), strings.Join(names, ", "))
}

// runSetup runs the playbook's setup script and returns its exit code and the ends of its output
func runSetup(ctx context.Context, sb sandbox.Sandbox, job JobConfig, user sandbox.User) (int, string, error) {
	// Only the ends of the output are kept, since a setup script can print without end for its whole timeout
	out := agent.NewHeadTail(4000, 4000)
	res, err := sb.Exec(ctx, sandbox.ExecRequest{Cmd: []string{"bash", "-lc", job.Setup}, WorkDir: sandbox.WorkspaceDir, User: user, Env: job.Env, Stdout: out, Stderr: out, Timeout: 10 * time.Minute})
	output, _ := out.String()
	return res.ExitCode, output, err
}

// collectArtifacts copies /ump/outputs into FileStorage
func (r *Runner) collectArtifacts(ctx context.Context, sb sandbox.Sandbox, run Run, rec *events.Recorder) {
	collected, err := r.collectDir(ctx, sb, "/ump/outputs", "runs/"+run.ID+"/artifacts/", maxArtifactsBytes)
	if len(collected) > 0 {
		rec.Emit(ctx, events.Event{Type: events.TypeLog, Payload: map[string]any{"message": fmt.Sprintf("Collected %d artifact(s)", len(collected)), "artifacts": collected}})
	}
	if err != nil {
		rec.Emit(ctx, events.Event{Type: events.TypeLog, Payload: map[string]any{"message": "Could not collect every artifact: " + err.Error()}})
	}
}

// collectCandidates keeps the scripts the agent wrote under /ump/candidates, which reflection may promote to the toolkit
func (r *Runner) collectCandidates(ctx context.Context, sb sandbox.Sandbox, run Run) {
	_, err := r.collectDir(ctx, sb, "/ump/candidates", "runs/"+run.ID+"/candidates/", maxCandidatesBytes)
	if err != nil {
		slog.WarnContext(ctx, "Failed to collect candidate scripts", slog.String("run", run.ID), slog.Any("error", err))
	}
}

// collectDir copies the regular files of a sandbox directory into FileStorage under a prefix, returning the files it stored before any error
func (r *Runner) collectDir(ctx context.Context, sb sandbox.Sandbox, dir, prefix string, limit int64) ([]string, error) {
	archive, err := sb.Archive(ctx, dir, limit)
	if err != nil {
		return nil, err
	}
	defer archive.Close()

	tr := tar.NewReader(archive)
	var collected []string
	var skipped error
	entries := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return collected, skipped
		}
		if err != nil {
			return collected, err
		}

		// Entry names are relative to the directory, and cleaning them keeps every stored name under the prefix
		name := strings.TrimPrefix(path.Clean("/"+hdr.Name), "/")
		if name == ".keep" || name == "" {
			continue
		}
		entries++
		if entries > maxCollectedEntries {
			return collected, fmt.Errorf("%w: only %d files and folders are kept", sandbox.ErrOutputTooLarge, maxCollectedEntries)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		// The filesystem storage can't list a run's files again once one of them has such a name, and Postgres refuses it
		if !utf8.ValidString(name) {
			skipped = fmt.Errorf("the name of the file %q is not valid UTF-8", name)
			continue
		}

		// A sparse file unpacks to far more than it takes up in the archive, so the archive's own limit doesn't bound the files
		if hdr.Size > limit {
			return collected, fmt.Errorf("%w: the files are larger than allowed", sandbox.ErrOutputTooLarge)
		}
		limit -= hdr.Size

		err = r.d.Storage.Save(ctx, prefix+name, tr)
		if err != nil {
			return collected, fmt.Errorf("failed to store %s: %w", name, err)
		}
		collected = append(collected, name)
	}
}

// attachUtilityModel resolves the job's utility model for ump llm and verification, falling back to the run's model
func (r *Runner) attachUtilityModel(ctx context.Context, live *LiveRun) {
	live.Utility, live.UtilModel, live.UtilEffort = live.Provider, live.Model, live.Job.Effort
	id := live.Job.UtilityModelID
	if id == live.Job.ModelID {
		live.UtilEffort = live.Job.UtilityEffort
		return
	}
	p, m, err := r.d.Models.Resolve(ctx, live.Run.WorkspaceID, id)
	if err != nil {
		slog.WarnContext(ctx, "Failed to resolve the utility model", slog.String("run", live.Run.ID), slog.String("model", id), slog.Any("error", err))
		return
	}
	live.Utility, live.UtilModel, live.UtilEffort = p, m, live.Job.UtilityEffort
}

func (r *Runner) heartbeat(ctx context.Context, runID string, cancel context.CancelCauseFunc) {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cancelRequested, err := r.d.Runs.Heartbeat(ctx, runID)

			// A run whose workspace was deleted while it started has no row left that anyone could cancel or count it by
			if cancelRequested || database.IsNotFound(err) {
				cancel(errCancelled)
			}
		}
	}
}

// finish writes the final result and releases the job's concurrency slot
func (r *Runner) finish(ctx context.Context, run Run, final Final) {
	// A fresh context makes sure the result is recorded even when the run's context was canceled
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()

	// The runs list returns both texts for every run of a page, and a model or server can write megabytes into them
	final.Summary, _ = agent.Truncate(final.Summary, maxSummary/2, maxSummary/2)
	final.Error, _ = agent.Truncate(final.Error, maxError, 0)

	ok, err := r.d.Runs.Finish(ctx, run.ID, final)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to record run result", slog.String("run", run.ID), slog.Any("error", err))
		return
	}
	if !ok {
		return
	}
	r.publishStatus(ctx, run, final.Status)
	r.d.Notifier.RunFinished(ctx, run, final)
}

func (r *Runner) publishStatus(ctx context.Context, run Run, status string) {
	events.PublishWorkspace(ctx, r.d.Bus, run.WorkspaceID, map[string]any{"kind": "run", "runId": run.ID, "jobId": run.JobID, "status": status})
	raw, _ := json.Marshal(events.Message{Kind: "status", Status: status})
	_ = r.d.Bus.Publish(ctx, events.RunTopic(run.ID), raw)
}

func startOfDay(t time.Time) int64 {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).UnixMilli()
}

// costObserver adds each agent model call's cost to the live run, so the broker can hold ump llm calls to the run's cost limit
type costObserver struct {
	agent.Observer
	live *LiveRun
}

func (o costObserver) OnLLMCall(turn int, resp *llm.Response, cost int64, latency time.Duration, err error) {
	o.live.AddAgentCost(cost)
	o.Observer.OnLLMCall(turn, resp, cost, latency, err)
}

// OnCompaction counts the summary call like any other agent call, since embedding hides the inner observer's optional methods
func (o costObserver) OnCompaction(c agent.Compaction) {
	o.live.AddAgentCost(c.Cost)
	if inner, ok := o.Observer.(agent.CompactionObserver); ok {
		inner.OnCompaction(c)
	}
}

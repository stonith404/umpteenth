package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/jobs/jobsdb"
	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/playbook"
	"github.com/stonith404/umpteenth/backend/internal/runner"
	"github.com/stonith404/umpteenth/backend/internal/runs"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/settings"
)

// Trigger starts a run of the job through its actor, which applies the concurrency policy
func (m *Module) Trigger(ctx context.Context, workspaceID, jobID string, req runs.TriggerRequest) (runs.TriggerResult, error) {
	err := m.JobExists(ctx, workspaceID, jobID)
	if err != nil {
		return runs.TriggerResult{}, err
	}
	// Checked before the job's actor is called, since an actor on another replica can't tell the caller why it refused
	err = m.deps.Runs.CheckTrigger(ctx, workspaceID)
	if err != nil {
		return runs.TriggerResult{}, err
	}
	var res runs.TriggerResult
	err = m.invoke(ctx, jobID, methodTrigger, req, &res)
	return res, err
}

// RunFinished implements runner.Notifier and releases the job's concurrency slot
func (m *Module) RunFinished(ctx context.Context, run runner.Run, _ runner.Final) {
	// A lost notification only delays the next queued run until the job's next turn repairs it, so it is logged rather than returned
	err := m.invoke(ctx, run.JobID, methodRunFinished, nil, nil)
	if err != nil {
		slog.WarnContext(ctx, "Failed to tell the job that its run finished", slog.String("job", run.JobID), slog.String("run", run.ID), slog.Any("error", err))
	}
}

// Reschedule re-arms the job's schedule alarm after a change
func (m *Module) Reschedule(ctx context.Context, jobID string) error {
	return m.invoke(ctx, jobID, methodReschedule, nil, nil)
}

// Forget releases a job's schedule and actor state before its workspace is deleted
func (m *Module) Forget(ctx context.Context, jobID string) error {
	return m.invoke(ctx, jobID, methodForget, nil, nil)
}

// ListJobIDs lists every job of the workspace, archived ones included, since those can still hold actor state
func (m *Module) ListJobIDs(ctx context.Context, workspaceID string) ([]string, error) {
	ids, err := m.queries.ListJobIDs(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	return ids, nil
}

// JobExists checks that a live job exists in the workspace
func (m *Module) JobExists(ctx context.Context, workspaceID, jobID string) error {
	_, err := m.getJob(ctx, workspaceID, jobID)
	return err
}

func (m *Module) getJob(ctx context.Context, workspaceID, jobID string) (jobsdb.Job, error) {
	job, err := m.queries.GetJob(ctx, jobsdb.GetJobParams{WorkspaceID: workspaceID, ID: jobID})
	if database.IsNotFound(err) {
		return jobsdb.Job{}, apperror.NotFound("Job")
	} else if err != nil {
		return jobsdb.Job{}, fmt.Errorf("failed to load job: %w", err)
	}
	return job, nil
}

// newRun prepares a run row for a trigger, deciding the mode from the current playbook
func (m *Module) newRun(ctx context.Context, job jobsdb.Job, req runs.TriggerRequest) (runs.NewRun, error) {
	number, err := m.queries.NextRunNumber(ctx, jobsdb.NextRunNumberParams{WorkspaceID: job.WorkspaceID, ID: job.ID})
	if err != nil {
		return runs.NewRun{}, fmt.Errorf("failed to allocate run number: %w", err)
	}

	mode, _, err := m.nextMode(ctx, job)
	if err != nil {
		return runs.NewRun{}, err
	}

	return runs.NewRun{
		WorkspaceID:     job.WorkspaceID,
		JobID:           job.ID,
		Number:          number,
		Mode:            mode,
		Trigger:         req.Trigger,
		TriggeredBy:     req.TriggeredBy,
		Input:           req.Input,
		Instructions:    req.Instructions,
		PlaybookVersion: job.PlaybookVersion,
		ModelID:         job.ModelID,
		Status:          runner.StatusQueued,
	}, nil
}

// nextMode derives the mode of the job's next run from its playbook and history, and why it is demoted when it is
// Nothing learned yet explores, know-how assists, and a main script runs without the agent unless repeated fallbacks or handovers demoted the job
func (m *Module) nextMode(ctx context.Context, job jobsdb.Job) (mode, demotion string, err error) {
	content, err := m.deps.Playbooks.Content(ctx, job.ID, job.PlaybookVersion)
	if err != nil {
		return "", "", fmt.Errorf("failed to load the playbook: %w", err)
	}
	mode = modeFor(content, job.Graduate)
	if mode == ModeScripted {
		demotion, err = m.demotion(ctx, job)
		if err != nil {
			return "", "", err
		}
		if demotion != "" {
			mode = ModeAssisted
		}
	}
	return mode, demotion, nil
}

// modeFor applies the mode rules to a job's current playbook and whether it may graduate, where a scripted job can still turn out to be demoted
// The job page and the jobs list both decide the next mode here, so they never disagree
func modeFor(content playbook.Content, graduate bool) string {
	switch {
	case content.IsEmpty():
		return ModeExplore
	case content.Main == nil || !graduate:
		return ModeAssisted
	}
	return ModeScripted
}

// demotion applies the demotion rules to the job's latest scripted runs since it graduated, and returns the cause or an empty string
// The job stays demoted until reflection graduates it again, which moves the graduated version past these runs
func (m *Module) demotion(ctx context.Context, job jobsdb.Job) (string, error) {
	// A job with graduation turned off never runs its main script, so it is never demoted and nothing may report it as such
	if !job.Graduate {
		return "", nil
	}

	rows, err := m.queries.RecentScriptedRuns(ctx, jobsdb.RecentScriptedRunsParams{WorkspaceID: job.WorkspaceID, JobID: job.ID, SinceVersion: deref(job.GraduatedVersion), MaxRuns: demotionWindow})
	if err != nil {
		return "", fmt.Errorf("failed to load recent scripted runs: %w", err)
	}
	runs := make([]scriptedRun, len(rows))
	for i, r := range rows {
		runs[i] = scriptedRun{FellBack: r.FellBack, HandedOver: r.HandedOver}
	}
	return demotedBy(runs), nil
}

// Demotion rules, decided on 2026-10-24
const (
	// demotionWindow is how many of a job's latest finished scripted runs since it graduated the rules look at
	demotionWindow = 5
	// maxHandovers is how many of those runs may hand a case over to the agent before main counts as leaving it most of the job
	maxHandovers = 2
)

// scriptedRun is what the demotion rules need to know about one finished scripted run
type scriptedRun struct {
	FellBack, HandedOver bool
}

// demotedBy applies the demotion rules to a job's latest scripted runs since it graduated, newest first
// The two latest runs that didn't hand over both falling back means main is broken, and a handover neither counts toward that nor resets it
func demotedBy(runs []scriptedRun) string {
	handovers := 0
	var fellBack []bool
	for _, r := range runs {
		if r.HandedOver {
			handovers++
			continue
		}
		fellBack = append(fellBack, r.FellBack)
	}
	switch {
	case len(fellBack) >= 2 && fellBack[0] && fellBack[1]:
		return runner.DemotedFellBack
	case handovers > maxHandovers:
		return runner.DemotedHandedOver
	}
	return ""
}

// Demotion returns why a job is demoted, or an empty string when it isn't, which reflection needs to decide whether the job may graduate again
func (m *Module) Demotion(ctx context.Context, workspaceID, jobID string) (string, error) {
	job, err := m.getJob(ctx, workspaceID, jobID)
	if err != nil {
		return "", err
	}
	return m.demotion(ctx, job)
}

// LoadForRun implements runner.JobLoader: the job merged with workspace defaults and its playbook
func (m *Module) LoadForRun(ctx context.Context, workspaceID, jobID string, playbookVersion int64) (runner.JobConfig, error) {
	job, err := m.getJob(ctx, workspaceID, jobID)
	if err != nil {
		return runner.JobConfig{}, err
	}
	dto, err := toDto(job)
	if err != nil {
		return runner.JobConfig{}, err
	}
	ws, err := m.deps.Settings.Get(ctx, workspaceID)
	if err != nil {
		return runner.JobConfig{}, err
	}

	limits := m.deps.MaxLimits.Clamp(mergeLimits(ws.DefaultLimits, dto.Limits))
	cfg := runner.JobConfig{
		ID:                   job.ID,
		Instruction:          job.Instruction,
		SuccessCriteria:      dto.Spec.SuccessCriteria,
		BaseImage:            ws.DefaultImage,
		Network:              sandbox.NetworkPolicy(job.Network),
		AllowedDomains:       dto.AllowedDomains,
		AllowPrivateNetwork:  job.AllowPrivateNetwork,
		RunAsRoot:            job.RunAsRoot,
		Mounts:               dto.Mounts,
		SelfImprove:          job.SelfImprove,
		Graduate:             job.Graduate,
		InstructionChangedAt: job.InstructionChangedAt,
		Limits:               runner.Limits{TimeoutSeconds: limits.TimeoutSeconds, MaxTurns: limits.MaxTurns, MaxCost: usdToMicro(limits.MaxCostUSD), CPUs: limits.CPUs, MemoryMB: limits.MemoryMB},
		DailySpendLimit:      usdToMicro(ws.DailySpendLimit),
		SideEffects:          dto.Spec.SideEffects,
		Timezone:             deref(job.Timezone),
	}
	for _, o := range dto.Spec.Outputs {
		cfg.OutputNames = append(cfg.OutputNames, o.Name)
		cfg.Outputs = append(cfg.Outputs, describeField(o))
	}
	for _, in := range dto.Spec.Inputs {
		cfg.InputNames = append(cfg.InputNames, in.Name)
		cfg.Inputs = append(cfg.Inputs, describeField(in))
	}
	if deref(job.Image) != "" {
		cfg.BaseImage = *job.Image
	}

	// Each role runs on the job's own model or the workspace default for it
	agent, utility, reflection := m.roleModels(ctx, workspaceID, ws, jobFields{
		ModelID: job.ModelID, Effort: job.Effort,
		UtilityModelID: job.UtilityModelID, UtilityEffort: job.UtilityEffort,
		ReflectionModelID: job.ReflectionModelID, ReflectionEffort: job.ReflectionEffort,
	})
	cfg.ModelID, cfg.Effort = agent.ID, agent.Effort
	cfg.UtilityModelID, cfg.UtilityEffort = utility.ID, utility.Effort
	cfg.ReflectionModelID, cfg.ReflectionEffort = reflection.ID, reflection.Effort

	// The playbook version is fixed when the run is created, so a run never sees a half-applied change
	content, err := m.deps.Playbooks.Content(ctx, job.ID, playbookVersion)
	if err != nil {
		return runner.JobConfig{}, err
	}
	err = cfg.ApplyPlaybook(content)
	if err != nil {
		return runner.JobConfig{}, err
	}

	if m.deps.Secrets != nil {
		cfg.Env, err = m.deps.Secrets.EnvForJob(ctx, workspaceID, jobID)
		if err != nil {
			return runner.JobConfig{}, fmt.Errorf("failed to load job secrets: %w", err)
		}
	}
	if m.deps.Skills != nil {
		cfg.Skills, err = m.deps.Skills.JobSkills(ctx, workspaceID, jobID)
		if err != nil {
			return runner.JobConfig{}, fmt.Errorf("failed to load job skills: %w", err)
		}
	}
	return cfg, nil
}

// describeField renders a declared input or output for prompts, e.g. "count (integer): How many stories to report"
func describeField(f IOField) string {
	desc := f.Name + " (" + f.Type + ")"
	if f.Description != "" {
		desc += ": " + f.Description
	}
	return desc
}

func domainsJSON(domains []string) string {
	if domains == nil {
		domains = []string{}
	}
	raw, _ := json.Marshal(domains)
	return string(raw)
}

// mountsJSON stores the job's folders, where no mounts is an empty list rather than null
func mountsJSON(mounts []sandbox.Mount) string {
	if mounts == nil {
		mounts = []sandbox.Mount{}
	}
	raw, _ := json.Marshal(mounts)
	return string(raw)
}

// usdToMicro converts dollars to micro-USD, rounding so that e.g. $0.29 doesn't become 289999 through float error
func usdToMicro(usd float64) int64 {
	return int64(math.Round(usd * 1e6))
}

// mergeLimits puts the job's own limits over the workspace defaults
func mergeLimits(l settings.Limits, o LimitOverrides) settings.Limits {
	if o.TimeoutSeconds != nil {
		l.TimeoutSeconds = *o.TimeoutSeconds
	}
	if o.MaxTurns != nil {
		l.MaxTurns = *o.MaxTurns
	}
	if o.MaxCostUSD != nil {
		l.MaxCostUSD = *o.MaxCostUSD
	}
	if o.CPUs != nil {
		l.CPUs = *o.CPUs
	}
	if o.MemoryMB != nil {
		l.MemoryMB = *o.MemoryMB
	}
	return l
}

// jobFields are the editable fields shared by create and update
type jobFields struct {
	Name        string  `json:"name" minLength:"1" maxLength:"200"`
	Instruction string  `json:"instruction" minLength:"1" maxLength:"20000" doc:"What the agent does, which it reads on every run"`
	Spec        *Spec   `json:"spec,omitempty" doc:"The spec compiled from the instruction"`
	ModelID     *string `json:"modelId,omitempty" doc:"Model that drives the agent, the workspace's agent model when omitted"`
	Effort      *string `json:"effort,omitempty" maxLength:"32" doc:"Reasoning effort level of the agent model, sent only when the model accepts it; when omitted, the workspace's agent effort if the job uses the agent model, otherwise the provider's default"`
	// UtilityModelID and ReflectionModelID override the workspace's utility and reflection models for this job, and their effort levels work like effort
	UtilityModelID    *string `json:"utilityModelId,omitempty" doc:"Model that verifies the job's results and answers ump llm, the workspace's utility model when omitted"`
	UtilityEffort     *string `json:"utilityEffort,omitempty" maxLength:"32" doc:"Reasoning effort level of the utility model"`
	ReflectionModelID *string `json:"reflectionModelId,omitempty" doc:"Model that turns the job's runs into playbook updates, the workspace's reflection model when omitted"`
	ReflectionEffort  *string `json:"reflectionEffort,omitempty" maxLength:"32" doc:"Reasoning effort level of the reflection model"`
	Image             *string `json:"image,omitempty" maxLength:"500" doc:"Base image of the sandbox, the workspace's default image when omitted"`
	Network           string  `json:"network,omitempty" enum:"none,internet,allowlist,unrestricted" doc:"What the sandbox may reach, internet when omitted; allowlist limits it to allowedDomains"`
	// AllowedDomains are what an allowlist job may reach, e.g. api.github.com or *.example.com
	AllowedDomains []string `json:"allowedDomains,omitempty" maxItems:"100"`
	// AllowPrivateNetwork lets an internet or allowlist job reach private ranges such as the LAN, which are blocked otherwise
	AllowPrivateNetwork bool `json:"allowPrivateNetwork,omitempty"`
	RunAsRoot           bool `json:"runAsRoot,omitempty"`
	// Mounts are host folders from sandbox.folders, which only instance admins may set
	Mounts      []sandbox.Mount `json:"mounts,omitempty" maxItems:"8" doc:"Host folders from sandbox.folders this job may use, which only instance admins can set"`
	Limits      LimitOverrides  `json:"limits,omitzero"`
	SelfImprove *bool           `json:"selfImprove,omitempty" doc:"Whether reflection after runs improves the job's playbook, true when omitted"`
	Graduate    *bool           `json:"graduate,omitempty" doc:"Whether the job may graduate to a script that runs without the agent, true when omitted"`
	Concurrency string          `json:"concurrency,omitempty" enum:"skip,queue,parallel" doc:"What a trigger during an active run does, skip when omitted"`
	Cron        *string         `json:"cron,omitempty" maxLength:"100" doc:"Five-field cron expression or a descriptor such as @daily, for a job that runs on a schedule"`
	Timezone    *string         `json:"timezone,omitempty" maxLength:"100" doc:"IANA time zone of the schedule, UTC when omitted"`
	Paused      bool            `json:"paused,omitempty" doc:"Whether the schedule and the webhook are paused, which leaves manual and API runs alone"`
}

// jobPatch is a partial update: omitted fields keep their value, and an empty string clears an optional text field
type jobPatch struct {
	Name                *string          `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Instruction         *string          `json:"instruction,omitempty" minLength:"1" maxLength:"20000" doc:"What the agent does, which it reads on every run"`
	Spec                *Spec            `json:"spec,omitempty"`
	RebuildSpec         *bool            `json:"rebuildSpec,omitempty" doc:"Whether a changed instruction compiles the goal, success criteria, inputs, outputs, services and side effects again, true when omitted"`
	ModelID             *string          `json:"modelId,omitempty"`
	Effort              *string          `json:"effort,omitempty" maxLength:"32"`
	UtilityModelID      *string          `json:"utilityModelId,omitempty"`
	UtilityEffort       *string          `json:"utilityEffort,omitempty" maxLength:"32"`
	ReflectionModelID   *string          `json:"reflectionModelId,omitempty"`
	ReflectionEffort    *string          `json:"reflectionEffort,omitempty" maxLength:"32"`
	Image               *string          `json:"image,omitempty" maxLength:"500"`
	Network             *string          `json:"network,omitempty" enum:"none,internet,allowlist,unrestricted"`
	AllowedDomains      *[]string        `json:"allowedDomains,omitempty" maxItems:"100"`
	AllowPrivateNetwork *bool            `json:"allowPrivateNetwork,omitempty"`
	RunAsRoot           *bool            `json:"runAsRoot,omitempty"`
	Mounts              *[]sandbox.Mount `json:"mounts,omitempty" maxItems:"8" doc:"Host folders from sandbox.folders this job may use, which only instance admins can set"`
	Limits              *LimitOverrides  `json:"limits,omitempty"`
	SelfImprove         *bool            `json:"selfImprove,omitempty"`
	Graduate            *bool            `json:"graduate,omitempty"`
	Concurrency         *string          `json:"concurrency,omitempty" enum:"skip,queue,parallel"`
	Cron                *string          `json:"cron,omitempty" maxLength:"100" doc:"Five-field cron expression or a descriptor such as @daily, where an empty string stops the schedule"`
	Timezone            *string          `json:"timezone,omitempty" maxLength:"100"`
	Paused              *bool            `json:"paused,omitempty" doc:"Whether the schedule and the webhook are paused, which leaves manual and API runs alone"`
}

// fieldsOf returns a stored job's editable fields, the base that a patch is applied to
func fieldsOf(j jobsdb.Job) (jobFields, error) {
	d, err := toDto(j)
	if err != nil {
		return jobFields{}, err
	}
	return jobFields{
		Name:                d.Name,
		Instruction:         d.Instruction,
		Spec:                &d.Spec,
		ModelID:             d.ModelID,
		Effort:              d.Effort,
		UtilityModelID:      d.UtilityModelID,
		UtilityEffort:       d.UtilityEffort,
		ReflectionModelID:   d.ReflectionModelID,
		ReflectionEffort:    d.ReflectionEffort,
		Image:               d.Image,
		Network:             d.Network,
		AllowedDomains:      d.AllowedDomains,
		AllowPrivateNetwork: d.AllowPrivateNetwork,
		RunAsRoot:           d.RunAsRoot,
		Mounts:              d.Mounts,
		Limits:              d.Limits,
		SelfImprove:         &d.SelfImprove,
		Graduate:            &d.Graduate,
		Concurrency:         d.Concurrency,
		Cron:                d.Cron,
		Timezone:            d.Timezone,
		Paused:              d.Paused,
	}, nil
}

// apply overlays the fields present in the patch
func (p jobPatch) apply(f *jobFields) {
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&f.Name, p.Name)
	set(&f.Instruction, p.Instruction)
	set(&f.Network, p.Network)
	set(&f.Concurrency, p.Concurrency)
	if p.Spec != nil {
		f.Spec = p.Spec
	}
	if p.Limits != nil {
		f.Limits = *p.Limits
	}
	if p.RunAsRoot != nil {
		f.RunAsRoot = *p.RunAsRoot
	}
	if p.AllowedDomains != nil {
		f.AllowedDomains = *p.AllowedDomains
	}
	if p.Mounts != nil {
		f.Mounts = *p.Mounts
	}
	if p.AllowPrivateNetwork != nil {
		f.AllowPrivateNetwork = *p.AllowPrivateNetwork
	}
	if p.Paused != nil {
		f.Paused = *p.Paused
	}

	// A level was picked for its model, so a changed model drops it unless the same patch sets one
	for _, role := range []struct{ id, picked, effort **string }{
		{&f.ModelID, &p.ModelID, &f.Effort}, {&f.UtilityModelID, &p.UtilityModelID, &f.UtilityEffort}, {&f.ReflectionModelID, &p.ReflectionModelID, &f.ReflectionEffort},
	} {
		if *role.picked != nil && **role.picked != deref(*role.id) {
			*role.effort = nil
		}
	}

	// Optional fields are replaced as given, so an empty string reaches normalize and clears them
	for _, opt := range []struct{ dst, src **string }{
		{&f.ModelID, &p.ModelID}, {&f.Effort, &p.Effort}, {&f.UtilityModelID, &p.UtilityModelID}, {&f.UtilityEffort, &p.UtilityEffort},
		{&f.ReflectionModelID, &p.ReflectionModelID}, {&f.ReflectionEffort, &p.ReflectionEffort}, {&f.Image, &p.Image}, {&f.Cron, &p.Cron}, {&f.Timezone, &p.Timezone},
	} {
		if *opt.src != nil {
			*opt.dst = *opt.src
		}
	}
	if p.SelfImprove != nil {
		f.SelfImprove = p.SelfImprove
	}
	if p.Graduate != nil {
		f.Graduate = p.Graduate
	}
}

func (f *jobFields) normalize() error {
	f.Name = strings.TrimSpace(f.Name)
	f.Instruction = strings.TrimSpace(f.Instruction)

	// The length checks run before trimming, so text made only of spaces has to be caught here
	if f.Name == "" {
		return apperror.InvalidField("name", "required", "must not be empty")
	}
	if f.Instruction == "" {
		return apperror.InvalidField("instruction", "required", "must not be empty")
	}
	if f.Network == "" {
		f.Network = "internet"
	}
	domains, err := normalizeDomains(f.AllowedDomains)
	if err != nil {
		return err
	}
	f.AllowedDomains = domains
	if f.Network == string(sandbox.NetworkAllowlist) && len(f.AllowedDomains) == 0 {
		return apperror.InvalidField("allowedDomains", "required", "an allow-list job needs at least one domain")
	}
	if f.Concurrency == "" {
		f.Concurrency = ConcurrencySkip
	}
	if f.Cron != nil && strings.TrimSpace(*f.Cron) == "" {
		f.Cron = nil
	}
	for _, opt := range []**string{&f.ModelID, &f.Effort, &f.UtilityModelID, &f.UtilityEffort, &f.ReflectionModelID, &f.ReflectionEffort} {
		if *opt != nil && **opt == "" {
			*opt = nil
		}
	}
	if f.Image != nil && strings.TrimSpace(*f.Image) == "" {
		f.Image = nil
	}
	if f.Timezone != nil && strings.TrimSpace(*f.Timezone) == "" {
		f.Timezone = nil
	}
	if f.Spec == nil {
		f.Spec = &Spec{}
	}
	normalizeSpec(f.Spec)
	return validateSchedule(f.Cron, f.Timezone)
}

// domainPattern is a host name, optionally with a *. prefix that matches every name below it
var domainPattern = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// normalizeDomains lowercases and deduplicates an allow-list, rejecting entries the egress proxy couldn't match
func normalizeDomains(in []string) ([]string, error) {
	out := []string{}
	for i, d := range in {
		d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
		if d == "" || slices.Contains(out, d) {
			continue
		}
		if _, err := netip.ParseAddr(d); err == nil || !domainPattern.MatchString(d) || len(d) > 253 {
			return nil, apperror.InvalidField(fmt.Sprintf("allowedDomains[%d]", i), "invalid", "must be a host name such as api.example.com or *.example.com, without scheme, port or path")
		}
		out = append(out, d)
	}
	return out, nil
}

// maxSpecBytes is far above what the compile step writes, and keeps a page of the jobs list, which carries the inputs of up to 100 specs, at a few MB
const maxSpecBytes = 64 << 10

// encodeSpec returns a spec as it is stored
// It rejects inputs or outputs that share a name, since runs pass their values by name and the job page lists them by it
func encodeSpec(s *Spec) (string, error) {
	for _, list := range []struct {
		field  string
		fields []IOField
	}{{"spec.inputs", s.Inputs}, {"spec.outputs", s.Outputs}} {
		seen := make(map[string]bool, len(list.fields))
		for _, f := range list.fields {
			if seen[f.Name] {
				return "", apperror.InvalidField(list.field, "duplicate", fmt.Sprintf("has more than one field named %q", f.Name))
			}
			seen[f.Name] = true
		}
	}
	raw, _ := json.Marshal(s)
	if len(raw) > maxSpecBytes {
		return "", apperror.InvalidField("spec", "too_large", fmt.Sprintf("may take up at most %d KiB", maxSpecBytes>>10))
	}
	return string(raw), nil
}

// roleModel is the model a role runs on and its reasoning effort level
type roleModel struct {
	ID     string
	Effort llm.Effort
}

// inherit resolves a role from its own pick and the model it inherits without one
// A level is picked for one model, so a level set with a model goes only with it, while a level set without one applies to the inherited model
func inherit(id, effort *string, inherited roleModel) roleModel {
	if deref(id) != "" {
		return roleModel{ID: *id, Effort: llm.Effort(deref(effort))}
	}
	if deref(effort) != "" {
		inherited.Effort = llm.Effort(*effort)
	}
	return inherited
}

// roleModels resolves the agent, utility and reflection models of a job, where the job's own pick wins over the workspace default for the role
// Utility and reflection run on the job's agent model when neither the job nor the workspace picks a model for them
func (m *Module) roleModels(ctx context.Context, wid string, ws settings.WorkspaceSettings, f jobFields) (agent, utility, reflection roleModel) {
	own := func(id, effort *string, inherited roleModel) roleModel {
		// A model an admin disabled or its provider stopped listing falls back to the default, and the level picked for it goes with it
		if deref(id) != "" && !m.modelAvailable(ctx, wid, *id) {
			return inherited
		}
		return inherit(id, effort, inherited)
	}
	agent = own(f.ModelID, f.Effort, inherit(ws.AgentModelID, ws.AgentEffort, roleModel{}))
	utility = own(f.UtilityModelID, f.UtilityEffort, inherit(ws.UtilityModelID, ws.UtilityEffort, agent))
	reflection = own(f.ReflectionModelID, f.ReflectionEffort, inherit(ws.ReflectionModelID, ws.ReflectionEffort, agent))
	return agent, utility, reflection
}

// modelAvailable reports whether a job's model can still be picked, counting a failed check as available so the run reports the real error
func (m *Module) modelAvailable(ctx context.Context, workspaceID, modelID string) bool {
	if m.deps.Models == nil {
		return true
	}
	ok, err := m.deps.Models.ModelExists(ctx, workspaceID, modelID)
	return err != nil || ok
}

// models maps each model field of the job to its value, keyed by the field's API name
func (f *jobFields) models() map[string]*string {
	return map[string]*string{"modelId": f.ModelID, "utilityModelId": f.UtilityModelID, "reflectionModelId": f.ReflectionModelID}
}

// checkModel rejects a job model that is not an enabled model of the workspace, which would fail every run
func (m *Module) checkModel(ctx context.Context, workspaceID, field string, modelID *string) error {
	if modelID == nil || m.deps.Models == nil {
		return nil
	}
	ok, err := m.deps.Models.ModelExists(ctx, workspaceID, *modelID)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.InvalidField(field, "not_found", "is not an enabled model of this workspace")
	}
	return nil
}

// checkNetwork refuses a network the active sandbox adapter doesn't offer, such as the unrestricted network an operator turned off
// An adapter that can't be reached doesn't block saving, since the run would report the problem anyway
// A busy container engine can take seconds to answer, so the check gets the same bounded wait as the system info
func (m *Module) checkNetwork(ctx context.Context, network string) error {
	if m.deps.SandboxInfo == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	info, err := m.deps.SandboxInfo(ctx)
	if err != nil {
		return nil //nolint:nilerr // an unreachable adapter doesn't block saving
	}
	if info.Caps.SupportsNetwork(sandbox.NetworkPolicy(network)) {
		return nil
	}
	return apperror.InvalidField("network", "unsupported", "the sandbox backend doesn't offer this network")
}

// buildsImages reports whether the sandbox backend can build a job's Dockerfile, without which every run of the job would fail
// An unreachable adapter counts as able to, like in checkNetwork
func (m *Module) buildsImages(ctx context.Context) bool {
	if m.deps.SandboxInfo == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	info, err := m.deps.SandboxInfo(ctx)
	return err != nil || info.ImageBuilds
}

// checkMounts rejects a folder no configured base covers, or a mode its base doesn't allow
// It asks the adapter for the configured folders, so a job only stores what the running backend can mount, and an unreachable adapter doesn't block saving
func (m *Module) checkMounts(ctx context.Context, mounts []sandbox.Mount) error {
	if len(mounts) == 0 || m.deps.SandboxInfo == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	info, err := m.deps.SandboxInfo(ctx)
	if err != nil {
		return nil //nolint:nilerr // an unreachable adapter doesn't block saving
	}
	err = sandbox.CheckMounts(info.Folders, mounts)
	if err != nil {
		return apperror.InvalidField("mounts", "invalid", err.Error())
	}
	return nil
}

// checkLimits refuses limits, the job's own or the workspace defaults, above the instance's caps, or with more CPUs than the sandbox backend can give, which would fail every run before it starts
// An unreachable adapter doesn't block saving, like in checkNetwork
func (m *Module) checkLimits(ctx context.Context, workspaceID string, overrides LimitOverrides) error {
	ws, err := m.deps.Settings.Get(ctx, workspaceID)
	if err != nil {
		return err
	}
	limits := mergeLimits(ws.DefaultLimits, overrides)
	err = m.deps.MaxLimits.Check("limits", limits)
	if err != nil {
		return err
	}

	if m.deps.SandboxInfo == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	info, err := m.deps.SandboxInfo(ctx)
	if err != nil {
		return nil //nolint:nilerr // an unreachable adapter doesn't block saving
	}
	if info.Caps.MaxCPUs > 0 && limits.CPUs > float64(info.Caps.MaxCPUs) {
		return apperror.InvalidField("limits.cpus", "too_high", fmt.Sprintf("must be at most %d, the number of CPUs the sandbox host has, and is %g", info.Caps.MaxCPUs, limits.CPUs))
	}
	return nil
}

// createJob stores a new job and its first playbook version when the spec proposes a Dockerfile
func (m *Module) createJob(ctx context.Context, workspaceID string, userID *string, f jobFields) (jobsdb.Job, error) {
	err := f.normalize()
	if err != nil {
		return jobsdb.Job{}, err
	}
	spec, err := encodeSpec(f.Spec)
	if err != nil {
		return jobsdb.Job{}, err
	}
	for field, id := range f.models() {
		err = m.checkModel(ctx, workspaceID, field, id)
		if err != nil {
			return jobsdb.Job{}, err
		}
	}
	err = m.checkNetwork(ctx, f.Network)
	if err != nil {
		return jobsdb.Job{}, err
	}
	err = m.checkMounts(ctx, f.Mounts)
	if err != nil {
		return jobsdb.Job{}, err
	}
	err = m.checkLimits(ctx, workspaceID, f.Limits)
	if err != nil {
		return jobsdb.Job{}, err
	}
	limits, _ := json.Marshal(f.Limits)
	id := database.NewID()
	err = m.queries.CreateJob(ctx, jobsdb.CreateJobParams{
		ID:                  id,
		WorkspaceID:         workspaceID,
		Name:                f.Name,
		Instruction:         f.Instruction,
		Spec:                spec,
		ModelID:             f.ModelID,
		Effort:              f.Effort,
		UtilityModelID:      f.UtilityModelID,
		UtilityEffort:       f.UtilityEffort,
		ReflectionModelID:   f.ReflectionModelID,
		ReflectionEffort:    f.ReflectionEffort,
		Image:               f.Image,
		Network:             f.Network,
		AllowedDomains:      domainsJSON(f.AllowedDomains),
		AllowPrivateNetwork: f.AllowPrivateNetwork,
		RunAsRoot:           f.RunAsRoot,
		Limits:              string(limits),
		Mounts:              mountsJSON(f.Mounts),
		SelfImprove:         f.SelfImprove == nil || *f.SelfImprove,
		Graduate:            f.Graduate == nil || *f.Graduate,
		Concurrency:         f.Concurrency,
		Cron:                f.Cron,
		Timezone:            f.Timezone,
		Paused:              f.Paused,
		CreatedBy:           userID,
		CreatedAt:           database.Now(),
	})
	if err != nil {
		return jobsdb.Job{}, fmt.Errorf("failed to create job: %w", err)
	}

	// A job that could not be fully set up is removed again, so a retried request doesn't leave a half-created duplicate behind
	err = m.setUpJob(ctx, workspaceID, id, userID, f)
	if err != nil {
		delErr := m.queries.DeleteJob(context.WithoutCancel(ctx), jobsdb.DeleteJobParams{WorkspaceID: workspaceID, ID: id})
		if delErr != nil {
			slog.WarnContext(ctx, "Failed to remove a job whose setup failed", slog.String("job", id), slog.Any("error", delErr))
		}
		return jobsdb.Job{}, err
	}
	return m.getJob(ctx, workspaceID, id)
}

// setUpJob stores the first playbook version of a new job and arms its schedule
func (m *Module) setUpJob(ctx context.Context, workspaceID, jobID string, userID *string, f jobFields) error {
	// A Dockerfile proposed by the compile step becomes the first playbook version
	if f.Spec.Dockerfile != nil && strings.TrimSpace(*f.Spec.Dockerfile) != "" {
		_, err := m.deps.Playbooks.Save(ctx, workspaceID, jobID, playbook.Content{Dockerfile: f.Spec.Dockerfile}, playbook.VersionMeta{
			Author: playbook.AuthorCompile, UserID: userID, Summary: "Environment proposed when the job was created",
		})
		if err != nil {
			return err
		}
	}
	return m.Reschedule(ctx, jobID)
}

// StateStore implements runner.JobState for one job
type StateStore struct {
	db      *database.DB
	queries *jobsdb.Queries
	locks   *stateLocks
	jobID   string
}

// ForJob implements runner.StateStores
func (m *Module) ForJob(jobID string) *StateStore {
	return &StateStore{db: m.deps.DB, queries: m.queries, locks: &m.stateLocks, jobID: jobID}
}

func (s *StateStore) Get(ctx context.Context, key string) (string, bool, error) {
	row, err := s.queries.GetState(ctx, jobsdb.GetStateParams{JobID: s.jobID, Key: key})
	if database.IsNotFound(err) {
		return "", false, s.checkNotDeleted(ctx)
	} else if err != nil {
		return "", false, err
	}
	return row.Value, true, nil
}

// checkNotDeleted tells state that was never written from state that went away with its job
// A run that still executes must not mistake the latter for a first run and repeat what earlier runs did
func (s *StateStore) checkNotDeleted(ctx context.Context) error {
	job, err := s.queries.GetJobUnscoped(ctx, s.jobID)
	if err != nil {
		return fmt.Errorf("failed to load job: %w", err)
	}
	if job.ArchivedAt != nil {
		return apperror.NotFound("Job")
	}
	return nil
}

func (s *StateStore) Set(ctx context.Context, key, value string) error {
	return s.set(ctx, key, value, nil)
}

// set writes a key, and with base only when the key's updatedAt still matches it, where 0 stands for a key that doesn't exist yet
func (s *StateStore) set(ctx context.Context, key, value string, base *int64) error {
	if len(key) > 200 || len(value) > 1<<20 {
		return apperror.InvalidField("state", "too_large", "keys are limited to 200 characters and values to 1 MiB")
	}

	// Writes to one job wait for their turn here first, since each one waiting on the job's row would hold a database connection the rest of the app needs
	unlock, err := s.locks.lock(ctx, s.jobID)
	if err != nil {
		return err
	}
	defer unlock()

	return s.db.InTx(ctx, func(tx *database.Tx) error {
		q := jobsdb.New(tx)

		// Writes from other replicas take turns on the job's row, so the state they leave behind together stays within the limits each of them checks
		locked, err := q.LockStateForWrite(ctx, s.jobID)
		if err != nil {
			return fmt.Errorf("failed to lock state: %w", err)
		}
		if locked == 0 {
			return apperror.NotFound("Job")
		}
		usage, err := q.StateUsage(ctx, s.jobID)
		if err != nil {
			return fmt.Errorf("failed to measure state: %w", err)
		}
		old, err := q.StateEntrySize(ctx, jobsdb.StateEntrySizeParams{JobID: s.jobID, Key: key})
		exists := !database.IsNotFound(err)
		if exists && err != nil {
			return fmt.Errorf("failed to load state: %w", err)
		}

		// Writes take turns on the job's row, so no other write lands between this check and this one
		if base != nil {
			err = checkStateBase(ctx, q, s.jobID, key, exists, *base)
			if err != nil {
				return err
			}
		}

		// A runaway script could otherwise write keys without bound, so new keys stop at a limit while existing ones stay writable
		if !exists && usage.Keys >= runner.MaxStateKeys {
			return apperror.InvalidField("state", "too_many", fmt.Sprintf("a job keeps at most %d state keys", runner.MaxStateKeys))
		}

		// Replacing a value frees the size of the old one
		size := usage.Bytes + int64(len(key)+len(value))
		if exists {
			size -= old
		}
		if size > runner.MaxStateBytes {
			return apperror.InvalidField("state", "too_large", fmt.Sprintf("keys and values of a job may total at most %d MiB", runner.MaxStateBytes>>20))
		}
		return q.SetState(ctx, jobsdb.SetStateParams{JobID: s.jobID, Key: key, Value: value, UpdatedAt: database.Now()})
	})
}

// checkStateBase refuses a write whose caller saw another version of the entry than the stored one
func checkStateBase(ctx context.Context, q *jobsdb.Queries, jobID, key string, exists bool, base int64) error {
	if !exists {
		if base != 0 {
			return apperror.Conflict("The state entry was deleted since it was loaded")
		}
		return nil
	}
	if base == 0 {
		return apperror.Conflict("This state key already exists")
	}
	row, err := q.GetState(ctx, jobsdb.GetStateParams{JobID: jobID, Key: key})
	if err != nil {
		return fmt.Errorf("failed to load state: %w", err)
	}
	if row.UpdatedAt != base {
		return apperror.Conflict("The state entry changed since it was loaded")
	}
	return nil
}

// stateLocks gives the writers of each job's state their turn on this replica
// Its zero value is ready to use
type stateLocks struct {
	mu   sync.Mutex
	jobs map[string]*stateLock
}

// stateLock is one job's turn, with the number of writers holding or waiting for it
type stateLock struct {
	turn    chan struct{}
	writers int
}

// lock waits for the job's turn, and gives up when the context ends
func (s *stateLocks) lock(ctx context.Context, jobID string) (unlock func(), err error) {
	s.mu.Lock()
	l, ok := s.jobs[jobID]
	if !ok {
		if s.jobs == nil {
			s.jobs = map[string]*stateLock{}
		}
		l = &stateLock{turn: make(chan struct{}, 1)}
		s.jobs[jobID] = l
	}
	l.writers++
	s.mu.Unlock()

	// The job's entry goes away with its last writer, so the map only holds jobs that are being written
	leave := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		l.writers--
		if l.writers == 0 {
			delete(s.jobs, jobID)
		}
	}
	select {
	case l.turn <- struct{}{}:
		return func() {
			<-l.turn
			leave()
		}, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}

// List returns all state entries of the job
func (s *StateStore) List(ctx context.Context) (map[string]string, error) {
	rows, err := s.queries.ListState(ctx, s.jobID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, s.checkNotDeleted(ctx)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Value
	}
	return out, nil
}

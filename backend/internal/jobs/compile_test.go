//go:build unit

package jobs

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/apperror"
	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/llm/fake"
	"github.com/stonith404/umpteenth/backend/internal/playbook"
	"github.com/stonith404/umpteenth/backend/internal/principal"
	"github.com/stonith404/umpteenth/backend/internal/runner"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
	"github.com/stonith404/umpteenth/backend/internal/settings"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

// fakeModels resolves every model to one fake provider
type fakeModels struct{ provider llm.Provider }

func (f fakeModels) ResolveModel(context.Context, string, string) (llm.Provider, string, error) {
	return f.provider, "fake-model", nil
}

func (f fakeModels) ModelExists(context.Context, string, string) (bool, error) { return true, nil }

// compileFixture is a module whose compile step answers from a fake provider, and a job to edit
type compileFixture struct {
	m        *Module
	provider *fake.Provider
	settings *settings.Module
	wid      string
	jobID    string
}

func newCompileFixture(t *testing.T) compileFixture {
	db := testutil.NewDatabaseForTest(t)
	provider := fake.New()
	sm := settings.New(settings.Dependencies{DB: db, Defaults: settings.Defaults{Image: "img", RetentionDays: 90}})
	var m *Module
	testutil.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		var err error
		m, err = New(Dependencies{
			DB:        db,
			Actors:    h,
			Runs:      &fakeQueue{db: db},
			Playbooks: playbook.New(playbook.Dependencies{DB: db}),
			Settings:  sm,
			Models:    fakeModels{provider: provider},
		})
		require.NoError(t, err)
	})

	// The job was compiled from its first instruction, then renamed and given a schedule in its settings
	ctx := context.Background()
	wid := testutil.SeedWorkspace(t, db)
	job, err := m.createJob(ctx, wid, nil, jobFields{
		Name:        "Stale PRs",
		Instruction: "Post stale PRs of acme/api to #eng",
		Spec: &Spec{
			Title:           "Stale PRs",
			Goal:            "Post stale PRs",
			Schedule:        &Schedule{Cron: "0 8 * * *", Timezone: "UTC"},
			SuccessCriteria: []string{"One message is posted to #eng"},
			Outputs:         []IOField{{Name: "count", Type: "integer"}},
			Network:         "internet",
		},
	})
	require.NoError(t, err)
	return compileFixture{m: m, provider: provider, settings: sm, wid: wid, jobID: job.ID}
}

// useModel gives the workspace a utility model, without which nothing is compiled
func (f compileFixture) useModel(t *testing.T) {
	require.NoError(t, f.settings.Set(context.Background(), f.wid, "utilityModelId", "model-1"))
}

// answer scripts the compile step's next spec
func (f compileFixture) answer(t *testing.T, spec map[string]any) {
	raw, err := json.Marshal(spec)
	require.NoError(t, err)
	f.provider.Enqueue(fake.ScriptedResponse{Text: string(raw)})
}

// patch applies a patch the way the update endpoint does, and returns the stored spec
func (f compileFixture) patch(t *testing.T, p jobPatch) Spec {
	ctx := context.Background()
	p, err := f.m.withRebuiltSpec(ctx, f.wid, f.jobID, p)
	require.NoError(t, err)
	applied, err := f.m.applyPatch(ctx, f.wid, f.jobID, p.apply)
	require.NoError(t, err)
	require.True(t, applied)
	job, err := f.m.getJob(ctx, f.wid, f.jobID)
	require.NoError(t, err)
	d, err := toDto(job)
	require.NoError(t, err)
	return d.Spec
}

// storedSpec is what the settings pages send back along with every change
func (f compileFixture) storedSpec(t *testing.T) *Spec {
	job, err := f.m.getJob(context.Background(), f.wid, f.jobID)
	require.NoError(t, err)
	d, err := toDto(job)
	require.NoError(t, err)
	return &d.Spec
}

func TestEditedInstructionRebuildsTheSpec(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	f.answer(t, map[string]any{
		"title": "Something else", "goal": "Post stale PRs to #ops", "schedule": nil,
		"successCriteria": []string{"One message is posted to #ops"},
		"inputs":          []any{}, "outputs": []map[string]any{{"name": "count", "type": "integer", "description": "Stale PRs"}},
		"mcp":     []map[string]any{{"server": "Slack", "why": "post the digest"}},
		"network": "none", "dockerfile": "FROM img", "sideEffects": []string{"Posts to Slack"},
		"questions": []map[string]any{{"question": "Which channel?", "options": []string{}}},
	})

	// The general settings card sends the stored spec with the new name and instruction
	sent := f.storedSpec(t)
	sent.Title = "Stale PRs to ops"
	spec := f.patch(t, jobPatch{Name: new("Stale PRs to ops"), Instruction: new("Post stale PRs of acme/api to #ops"), Spec: sent})

	// The description comes from the new instruction, and what mirrors the settings stays as the patch left it
	require.Equal(t, "Post stale PRs to #ops", spec.Goal)
	require.Equal(t, []string{"One message is posted to #ops"}, spec.SuccessCriteria)
	require.Equal(t, []string{"Posts to Slack"}, spec.SideEffects)
	require.Equal(t, "Slack", spec.MCP[0].Server)
	require.Equal(t, "Stale PRs to ops", spec.Title)
	require.Equal(t, "0 8 * * *", spec.Schedule.Cron)
	require.Equal(t, "internet", spec.Network)
	require.Nil(t, spec.Dockerfile)

	// The compile step saw the spec it replaces, so it can keep output names and fix what breaks a rule, and was told not to ask
	requests := f.provider.Requests()
	require.Len(t, requests, 1)
	prompt := requests[0].Messages[0].Text()
	require.Contains(t, prompt, "Post stale PRs of acme/api to #ops")
	require.Contains(t, prompt, "One message is posted to #eng")
	require.Contains(t, prompt, "follows the rules")
	require.Contains(t, prompt, "Ask no questions")
}

func TestSpecIsKeptWhenTheInstructionDoesNotChange(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)

	// Saving the unchanged instruction again, even with other spacing, costs no model call
	spec := f.patch(t, jobPatch{Name: new("Renamed"), Instruction: new("  Post stale PRs of acme/api to #eng\n"), Spec: f.storedSpec(t)})
	require.Equal(t, "Post stale PRs", spec.Goal)
	require.Empty(t, f.provider.Requests())
}

func TestPatchWithItsOwnDescriptionKeepsIt(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)

	// An API client that sends a new instruction together with a spec it wrote gets that spec
	own := f.storedSpec(t)
	own.SuccessCriteria = []string{"Written by hand"}
	spec := f.patch(t, jobPatch{Instruction: new("Something new"), Spec: own})
	require.Equal(t, []string{"Written by hand"}, spec.SuccessCriteria)
	require.Empty(t, f.provider.Requests())
}

func TestSpecIsKeptWhenTheRebuildIsTurnedOff(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)

	// A spec edited by hand survives a new instruction when the settings ask to keep it
	spec := f.patch(t, jobPatch{Instruction: new("Something new"), Spec: f.storedSpec(t), RebuildSpec: new(false)})
	require.Equal(t, "Post stale PRs", spec.Goal)
	require.Equal(t, []string{"One message is posted to #eng"}, spec.SuccessCriteria)
	require.Empty(t, f.provider.Requests())
}

func TestSpecIsKeptWithoutAModelToCompileWith(t *testing.T) {
	f := newCompileFixture(t)

	// Without a model the job was described by hand, so the instruction is saved and the spec stays
	spec := f.patch(t, jobPatch{Instruction: new("Something new")})
	require.Equal(t, "Post stale PRs", spec.Goal)
	require.Empty(t, f.provider.Requests())
}

func TestFailedRebuildSavesNothing(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	f.provider.Enqueue(fake.ScriptedResponse{Error: "provider down"})

	// A spec that could not be rebuilt would describe the old instruction, so the edit is refused as a whole
	_, err := f.m.withRebuiltSpec(context.Background(), f.wid, f.jobID, jobPatch{Instruction: new("Something new")})
	require.Error(t, err)
	job, err := f.m.getJob(context.Background(), f.wid, f.jobID)
	require.NoError(t, err)
	require.Equal(t, "Post stale PRs of acme/api to #eng", job.Instruction)
}

// denyAll is a limiter the workspace has used up, which remembers the keys it refused
type denyAll struct{ keys []string }

func (d *denyAll) Allow(_ context.Context, key string) (bool, time.Duration, error) {
	d.keys = append(d.keys, key)
	return false, 10 * time.Second, nil
}

func TestCompileIsRateLimitedPerCaller(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	limiter := &denyAll{}
	f.m.deps.CompileLimiter = limiter

	// The compile endpoint and an edited instruction are both refused before the model is called
	ctx := principal.WithPrincipal(context.Background(), principal.Principal{UserID: "u1", WorkspaceID: f.wid})
	in := &compileInput{}
	in.Body.Instruction = "Post stale PRs"
	_, err := f.m.compile(ctx, in)
	require.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	_, err = f.m.withRebuiltSpec(ctx, f.wid, f.jobID, jobPatch{Instruction: new("Something new")})
	require.True(t, apperror.IsCode(err, apperror.CodeRateLimited), err)
	require.Empty(t, f.provider.Requests())
	require.Equal(t, []string{"compile:" + f.wid + ":u1", "compile:" + f.wid + ":u1"}, limiter.keys)

	// An unchanged instruction needs no model call, so it doesn't count against the limit
	f.patch(t, jobPatch{Name: new("Renamed"), Instruction: new("Post stale PRs of acme/api to #eng")})
	require.Len(t, limiter.keys, 2)
}

func TestCleanQuestions(t *testing.T) {
	asked := []Question{
		{Question: " Which channel? ", Options: []string{"#eng", " #eng ", "", "#ops", "#dev", "#qa", "#all"}},
		{Question: "  ", Options: []string{"x"}},
		{Question: "Which repo?"},
		{Question: "Which branch?"},
		{Question: "Which label?"},
	}

	// Blank questions and answers go, duplicates collapse, and the lists stop at their caps
	got := cleanQuestions(asked, true)
	require.Len(t, got, maxQuestions)
	require.Equal(t, "Which channel?", got[0].Question)
	require.Equal(t, []string{"#eng", "#ops", "#dev", "#qa"}, got[0].Options)
	require.Equal(t, "Which repo?", got[1].Question)
	require.Equal(t, []string{}, got[1].Options)

	// Once the user answered, nothing is asked again
	require.Empty(t, cleanQuestions(asked, false))
}

// staticSkills is a workspace with a fixed skill catalog
type staticSkills []runner.Skill

func (s staticSkills) Skills(context.Context, string) ([]runner.Skill, error) { return s, nil }

func (s staticSkills) JobSkills(context.Context, string, string) ([]runner.Skill, error) {
	return s, nil
}

func TestCompileSuggestsConfiguredSkills(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	f.m.deps.Skills = staticSkills{{Name: "pdf", Description: "Fills PDF\nforms"}, {Name: "slack-style", Description: "Writes Slack messages"}}
	f.answer(t, map[string]any{
		"title": "Forms", "goal": "Fill the form", "schedule": nil, "successCriteria": []string{}, "inputs": []any{}, "outputs": []any{},
		"mcp": []any{}, "skills": []string{"pdf", "made-up", " pdf "}, "network": "none", "dockerfile": nil, "sideEffects": []string{}, "questions": []any{},
	})

	ctx := principal.WithPrincipal(context.Background(), principal.Principal{UserID: "u1", WorkspaceID: f.wid})
	in := &compileInput{}
	in.Body.Instruction = "Fill the tax form"
	out, err := f.m.compile(ctx, in)
	require.NoError(t, err)

	// Only skills that exist are suggested, each once
	require.Equal(t, []string{"pdf"}, out.Body.Skills)

	// The model saw each skill with its description
	prompt := f.provider.Requests()[0].Messages[0].Text()
	require.Contains(t, prompt, "Configured skills:\n- pdf: Fills PDF forms\n- slack-style: Writes Slack messages")

	// The rules name the workspace's default image and contain no stray format verb
	system := f.provider.Requests()[0].System[0].Text
	require.Contains(t, system, "FROM img.")
	require.NotContains(t, system, "%!")
}

// A Dockerfile that can't be built would fail every run of the job it was proposed for
func TestCompileProposesNoDockerfileWithoutImageBuilds(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	ctx := principal.WithPrincipal(context.Background(), principal.Principal{UserID: "u1", WorkspaceID: f.wid})
	in := &compileInput{}
	in.Body.Instruction = "Convert the video"

	for _, builds := range []bool{true, false} {
		f.m.deps.SandboxInfo = func(context.Context) (sandbox.Info, error) { return sandbox.Info{ImageBuilds: builds}, nil }
		f.answer(t, map[string]any{
			"title": "Video", "goal": "Convert it", "schedule": nil, "successCriteria": []string{}, "inputs": []any{}, "outputs": []any{},
			"mcp": []any{}, "skills": []string{}, "network": "internet", "dockerfile": "FROM img\nRUN apt-get install -y ffmpeg", "sideEffects": []string{}, "questions": []any{},
		})
		out, err := f.m.compile(ctx, in)
		require.NoError(t, err)
		require.Equal(t, builds, out.Body.Spec.Dockerfile != nil)
	}
}

func TestCompileReadsTimesInTheWritersTimezone(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	f.answer(t, map[string]any{
		"title": "Digest", "goal": "Post a digest", "schedule": map[string]any{"cron": "0 20 * * *", "timezone": "Europe/Zurich"},
		"successCriteria": []string{}, "inputs": []any{}, "outputs": []any{}, "mcp": []any{}, "skills": []string{},
		"network": "internet", "dockerfile": nil, "sideEffects": []string{}, "questions": []any{},
	})

	ctx := principal.WithPrincipal(context.Background(), principal.Principal{UserID: "u1", WorkspaceID: f.wid})
	in := &compileInput{}
	in.Body.Instruction = "Every day at 20:00, post a digest"
	in.Body.Timezone = "Europe/Zurich"
	out, err := f.m.compile(ctx, in)
	require.NoError(t, err)
	require.Equal(t, &Schedule{Cron: "0 20 * * *", Timezone: "Europe/Zurich"}, out.Body.Spec.Schedule)

	// The model was told the writer's zone, for times the text gives without one
	prompt := f.provider.Requests()[0].Messages[0].Text()
	require.Contains(t, prompt, "The writer's timezone is Europe/Zurich.")

	// A zone that doesn't resolve is refused before the model is called
	for _, zone := range []string{"Mars/Olympus", "Local"} {
		in.Body.Timezone = zone
		_, err = f.m.compile(ctx, in)
		require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
	}
	require.Len(t, f.provider.Requests(), 1)
}

func TestCompileWithoutATimezoneNamesNone(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	f.answer(t, map[string]any{
		"title": "Digest", "goal": "Post a digest", "schedule": nil, "successCriteria": []string{}, "inputs": []any{}, "outputs": []any{},
		"mcp": []any{}, "skills": []string{}, "network": "internet", "dockerfile": nil, "sideEffects": []string{}, "questions": []any{},
	})

	// An API client that sends no zone leaves the schedule to the text, or to UTC
	ctx := principal.WithPrincipal(context.Background(), principal.Principal{UserID: "u1", WorkspaceID: f.wid})
	in := &compileInput{}
	in.Body.Instruction = "Post a digest"
	_, err := f.m.compile(ctx, in)
	require.NoError(t, err)
	require.NotContains(t, f.provider.Requests()[0].Messages[0].Text(), "The writer's timezone")
}

// namedSecrets is a workspace with a fixed list of secrets, whose values the compile step never sees
type namedSecrets []string

func (s namedSecrets) EnvForJob(context.Context, string, string) (map[string]string, error) {
	return nil, nil
}

func (s namedSecrets) SecretNames(context.Context, string) ([]string, error) { return s, nil }

func TestCompileSuggestsSecrets(t *testing.T) {
	f := newCompileFixture(t)
	f.useModel(t)
	f.m.deps.Secrets = namedSecrets{"crowdin-token", "github"}
	f.answer(t, map[string]any{
		"title": "Context", "goal": "Add context", "schedule": nil, "successCriteria": []string{}, "inputs": []any{}, "outputs": []any{},
		"mcp": []any{}, "skills": []string{}, "network": "internet", "dockerfile": nil, "sideEffects": []string{}, "questions": []any{},
		"secrets": []map[string]any{
			{"envName": "CROWDIN_PERSONAL_TOKEN", "secret": "Crowdin-Token", "why": "The Crowdin CLI authenticates with it"},
			{"envName": "CROWDIN_PROJECT_ID", "secret": "missing", "why": "Names the project"},
			{"envName": " CROWDIN_PERSONAL_TOKEN ", "secret": "", "why": "Twice"},
			{"envName": "1BAD-NAME", "secret": "github", "why": "Not a variable name"},
		},
	})

	ctx := principal.WithPrincipal(context.Background(), principal.Principal{UserID: "u1", WorkspaceID: f.wid})
	in := &compileInput{}
	in.Body.Instruction = "Add translator context in Crowdin"
	out, err := f.m.compile(ctx, in)
	require.NoError(t, err)

	// Each variable comes once with a valid name, and only a secret that exists is matched, in its stored spelling
	require.Equal(t, []SecretNeed{
		{EnvName: "CROWDIN_PERSONAL_TOKEN", Secret: "crowdin-token", Why: "The Crowdin CLI authenticates with it"},
		{EnvName: "CROWDIN_PROJECT_ID", Secret: "", Why: "Names the project"},
	}, out.Body.Secrets)

	// The model saw the secret names
	prompt := f.provider.Requests()[0].Messages[0].Text()
	require.Contains(t, prompt, "Configured secrets: crowdin-token, github")
}

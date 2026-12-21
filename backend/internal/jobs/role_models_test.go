//go:build unit

package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/database"
	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/settings"
	"github.com/stonith404/umpteenth/backend/internal/testutil"
)

func TestEachRoleRunsOnTheModelAndEffortThatGoTogether(t *testing.T) {
	m, _, db := newTestModule(t)
	wid := testutil.SeedWorkspace(t, db)
	testutil.Exec(t, db, `INSERT INTO providers (id, workspace_id, name, kind, created_at) VALUES ('p1', $1, 'P', 'openai', $2)`, wid, database.Now())
	testutil.Exec(t, db, `INSERT INTO models (id, workspace_id, provider_id, model, created_at) VALUES ('job-model', $1, 'p1', 'glm-9', $2)`, wid, database.Now())

	// The workspace sets an agent and a reflection model, and a utility level for the agent model it inherits
	s := settings.New(settings.Dependencies{DB: db})
	for key, value := range map[string]string{"agentModelId": "agent-model", "agentEffort": "low", "utilityEffort": "max", "reflectionModelId": "reflection-model", "reflectionEffort": "high"} {
		require.NoError(t, s.Set(t.Context(), wid, key, value))
	}

	// The agent, utility and reflection models of a run
	type roles [3]roleModel
	load := func(f jobFields) roles {
		f.Name, f.Instruction = "n", "i"
		job, err := m.createJob(t.Context(), wid, nil, f)
		require.NoError(t, err)
		cfg, err := m.LoadForRun(t.Context(), wid, job.ID, 0)
		require.NoError(t, err)
		return roles{{cfg.ModelID, cfg.Effort}, {cfg.UtilityModelID, cfg.UtilityEffort}, {cfg.ReflectionModelID, cfg.ReflectionEffort}}
	}

	// A job without picks takes the workspace's, and the utility role runs on the agent model at its own level
	assert.Equal(t, roles{{"agent-model", "low"}, {"agent-model", "max"}, {"reflection-model", "high"}}, load(jobFields{}))

	// A job's level without a model of its own overrides the workspace's level on the inherited model
	got := load(jobFields{Effort: new("high"), ReflectionEffort: new("low")})
	assert.Equal(t, roles{{"agent-model", "high"}, {"agent-model", "max"}, {"reflection-model", "low"}}, got)

	// A job's own model leaves out the workspace's level, which was picked for another model, and the utility role follows the job's agent model
	got = load(jobFields{ModelID: new("job-model"), ReflectionModelID: new("job-model"), ReflectionEffort: new("max")})
	assert.Equal(t, roles{{"job-model", ""}, {"job-model", "max"}, {"job-model", "max"}}, got)

	// Once the job's own model is disabled, each role falls back to the workspace's model and level, since the job's level was picked for the disabled one
	job, err := m.createJob(t.Context(), wid, nil, jobFields{Name: "n", Instruction: "i", ModelID: new("job-model"), Effort: new("max"), UtilityModelID: new("job-model"), UtilityEffort: new("low")})
	require.NoError(t, err)
	m.deps.Models = unavailableModels{}
	cfg, err := m.LoadForRun(t.Context(), wid, job.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, roles{{"agent-model", "low"}, {"agent-model", "max"}, {"reflection-model", "high"}}, roles{{cfg.ModelID, cfg.Effort}, {cfg.UtilityModelID, cfg.UtilityEffort}, {cfg.ReflectionModelID, cfg.ReflectionEffort}})
}

func TestJobModelsMustBeEnabledModelsOfTheWorkspace(t *testing.T) {
	m, _, db := newTestModule(t)
	wid := testutil.SeedWorkspace(t, db)
	m.deps.Models = unavailableModels{}

	_, err := m.createJob(t.Context(), wid, nil, jobFields{Name: "n", Instruction: "i", ReflectionModelID: new("gone")})
	require.ErrorContains(t, err, "reflectionModelId")
}

// unavailableModels reports every model as disabled
type unavailableModels struct{}

func (unavailableModels) ResolveModel(context.Context, string, string) (llm.Provider, string, error) {
	return nil, "", errors.New("disabled")
}

func (unavailableModels) ModelExists(context.Context, string, string) (bool, error) {
	return false, nil
}

//go:build unit

package agent

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/stonith404/umpteenth/backend/internal/llm"
	"github.com/stonith404/umpteenth/backend/internal/sandbox"
)

func TestSystemBlocksWithoutSkillsAreUnchanged(t *testing.T) {
	// A job without skills keeps the blocks it had before skills existed, so its prompt cache keeps hitting
	blocks := SystemBlocks(PromptInput{Instruction: "Do it"})
	require.Equal(t, []llm.Block{{Text: baseInstructions, CacheBreakpoint: true}, {Text: "## The job\nDo it\n" + limitsSection(PromptLimits{}, false), CacheBreakpoint: true}}, blocks)

	blocks = SystemBlocks(PromptInput{Instruction: "Do it", Playbook: "Learned"})
	require.Len(t, blocks, 3)
	require.False(t, blocks[1].CacheBreakpoint)
	require.True(t, blocks[2].CacheBreakpoint)
}

func TestSystemBlocksListSkillsBeforeThePlaybook(t *testing.T) {
	skills := []PromptSkill{
		{Name: "alpha", Description: "Does A\n  with care", Path: "/ump/skills/alpha/SKILL.md"},
		{Name: "beta", Description: "Does B", Path: "/ump/skills/beta/SKILL.md"},
	}

	// Without a playbook, the skills block ends the cached prefix
	blocks := SystemBlocks(PromptInput{Instruction: "Do it", Skills: skills})
	require.Len(t, blocks, 3)
	require.False(t, blocks[1].CacheBreakpoint)
	require.True(t, blocks[2].CacheBreakpoint)
	require.Equal(t, skillsIntro+"- alpha: Does A with care (/ump/skills/alpha/SKILL.md)\n- beta: Does B (/ump/skills/beta/SKILL.md)\n", blocks[2].Text)

	// The playbook changes more often, so it comes after the skills and takes the breakpoint
	blocks = SystemBlocks(PromptInput{Instruction: "Do it", Skills: skills, Playbook: "Learned"})
	require.Len(t, blocks, 4)
	require.False(t, blocks[2].CacheBreakpoint)
	require.True(t, blocks[3].CacheBreakpoint)
	require.Equal(t, "## What earlier runs learned\nLearned", blocks[3].Text)
}

func TestSystemBlocksWarnThatThePlaybookPredatesAChangedInstruction(t *testing.T) {
	// Toolkit scripts written for the old instruction can leave out what the new one asks, so the agent checks them until reflection did
	blocks := SystemBlocks(PromptInput{Instruction: "Do it", Playbook: "Learned", InstructionChanged: true})
	require.Contains(t, blocks[2].Text, "The instruction changed since this was learned")
	require.True(t, strings.HasSuffix(blocks[2].Text, "\n\nLearned"))
}

func TestSystemBlocksStateHostFoldersInTheJobBlock(t *testing.T) {
	blocks := SystemBlocks(PromptInput{Instruction: "Do it", Mounts: []sandbox.Mount{
		{Name: "www", Path: "/var/www", Mode: sandbox.ModeReadWrite},
		{Name: "audit", Path: "/srv/audit", Mode: sandbox.ModeReadOnly},
	}})

	// The list changes only with the job, so it sits in the cached job block and the static one stays shared
	require.Equal(t, baseInstructions, blocks[0].Text)
	require.Contains(t, blocks[0].Text, "any /ump/folders/ mounts outlive the run")
	require.Contains(t, blocks[1].Text, "\n## Host folders\n")
	require.Contains(t, blocks[1].Text, "- /ump/folders/www (read-write, so changes are permanent and stay after the run ends)")
	require.Contains(t, blocks[1].Text, "- /ump/folders/audit (read-only)")

	// A job without folders keeps its job block unchanged, so its cache still matches
	require.NotContains(t, SystemBlocks(PromptInput{Instruction: "Do it"})[1].Text, "Host folders")
}

func TestSystemBlocksStateTheLimitsInTheJobBlock(t *testing.T) {
	limits := PromptLimits{Timeout: 90 * time.Minute, MaxTurns: 60, MaxCost: 2_000_000, CPUs: 0.5, MemoryMB: 1024}
	blocks := SystemBlocks(PromptInput{Instruction: "Do it", Limits: limits})

	// The limits never reach the static block, so editing them leaves the shared prefix cached
	require.Equal(t, baseInstructions, blocks[0].Text)
	require.True(t, blocks[1].CacheBreakpoint)
	require.Contains(t, blocks[1].Text, "\n## Limits\n- Time: 1 hour 30 minutes for the whole run,")
	require.Contains(t, blocks[1].Text, "- Turns: 60 model calls.")
	require.Contains(t, blocks[1].Text, "- Model cost: $2.00")
	require.Contains(t, blocks[1].Text, "- CPUs: 0.5.")
	require.Contains(t, blocks[1].Text, "- Memory: 1024 MB for the whole sandbox")
	require.Contains(t, blocks[1].Text, "- You don't run as root, so you can't install system packages.")

	// A cost limit of zero is off, so the prompt doesn't mention it
	limits.MaxCost = 0
	blocks = SystemBlocks(PromptInput{Instruction: "Do it", Limits: limits})
	require.NotContains(t, blocks[1].Text, "Model cost")

	// A job that runs as root learns that it may install system packages, while the static block stays the same
	blocks = SystemBlocks(PromptInput{Instruction: "Do it", Limits: limits, RunAsRoot: true})
	require.Equal(t, baseInstructions, blocks[0].Text)
	require.Contains(t, blocks[1].Text, "- You run as root, so you can install system packages.")
	require.NotContains(t, blocks[1].Text, "don't run as root")
}

func TestBaseInstructionsEndWithOwnerNotes(t *testing.T) {
	// Reflection finds what the owner has to act on by this heading, so the agent must be told to use it
	require.Contains(t, baseInstructions, OwnerNotesHeading)
	require.Contains(t, limitsSection(PromptLimits{}, false), OwnerNotesHeading)
}

func TestSuccessCriteriaDescribeTheEndState(t *testing.T) {
	blocks := SystemBlocks(PromptInput{Instruction: "Do it", SuccessCriteria: []string{"The digest was posted"}})
	require.Contains(t, blocks[1].Text, "\n## Success criteria\nWhat a successful run leaves behind. They add no steps.\n- The digest was posted\n")
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		45 * time.Second:          "45 seconds",
		time.Minute:               "1 minute",
		15 * time.Minute:          "15 minutes",
		time.Hour:                 "1 hour",
		90 * time.Minute:          "1 hour 30 minutes",
		2*time.Hour + time.Minute: "2 hours 1 minute",
	}
	for d, want := range cases {
		require.Equal(t, want, formatDuration(d), d.String())
	}
}

func TestUserMessageStatesTheTimeLeft(t *testing.T) {
	t0 := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)

	// The time left is rounded down, so the agent never counts on time it doesn't have
	msg := RunContext{Trigger: "manual", Time: t0, Deadline: t0.Add(14*time.Minute + 59*time.Second)}.UserMessage().Text()
	require.Contains(t, msg, "\nTime left: 14 minutes\n")

	msg = RunContext{Trigger: "manual", Time: t0, Deadline: t0.Add(20 * time.Second)}.UserMessage().Text()
	require.Contains(t, msg, "Time left: less than a minute")

	// A run without a deadline says nothing about time left
	msg = RunContext{Trigger: "manual", Time: t0}.UserMessage().Text()
	require.NotContains(t, msg, "Time left")
}

func TestUserMessageShowsTheJobState(t *testing.T) {
	t0 := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)

	// An empty state is named, so the agent knows it is the first run to save anything
	msg := RunContext{Trigger: "schedule", Time: t0, State: map[string]string{}}.UserMessage().Text()
	require.Contains(t, msg, "\nJob state: empty.\n")

	// A state that couldn't be read says nothing, rather than claiming the state is empty
	msg = RunContext{Trigger: "schedule", Time: t0}.UserMessage().Text()
	require.NotContains(t, msg, "Job state")

	// Keys come sorted, and a long multi-line value is folded onto one line and cut short with its size
	template := "<html>\n" + strings.Repeat("x", 300) + "\n</html>"
	msg = RunContext{Trigger: "schedule", Time: t0, State: map[string]string{"last_seen_id": "42", "email_template": template}}.UserMessage().Text()
	require.Contains(t, msg, "\nJob state (state_get reads a full value):\n- email_template: <html> xxx")
	require.Contains(t, msg, fmt.Sprintf("… (%d bytes)\n- last_seen_id: 42\n", len(template)))

	// Beyond the shown keys, the message points to ump state list for the rest
	many := map[string]string{}
	for i := range maxStateKeysShown + 3 {
		many[fmt.Sprintf("key_%03d", i)] = "v"
	}
	msg = RunContext{Trigger: "schedule", Time: t0, State: many}.UserMessage().Text()
	require.Contains(t, msg, "- … and 3 more keys, listed by `ump state list`\n")
}

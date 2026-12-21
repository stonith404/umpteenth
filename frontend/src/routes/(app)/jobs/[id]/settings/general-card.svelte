<script lang="ts">
	import { invalidate } from '$app/navigation';
	import type { Job, WorkspaceSettings } from '#lib/api/types.js';
	import FormCard from '#lib/components/form/form-card.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import JobService from '#lib/services/job-service.js';
	import { createForm } from '#lib/utils/form-util.js';
	import { cleanSpec } from '#lib/utils/job-util.js';
	import WarningIcon from 'phosphor-svelte/lib/Warning';
	import { z } from 'zod/v4';

	let { job, settings }: { job: Job; settings: WorkspaceSettings } = $props();

	const jobService = new JobService();

	const form = createForm(
		z.object({
			name: z.string().min(1, 'Required').max(200),
			instruction: z.string().min(1, 'Required').max(20000)
		}),
		{
			name: job.name,
			instruction: job.instruction
		}
	);
	const inputs = form.inputs;

	// Without a model the backend can't compile, so a changed instruction leaves the spec as it is and there is nothing to choose
	const canCompile = $derived(
		!!(job.utilityModelId || job.modelId || settings.utilityModelId || settings.agentModelId)
	);
	const instructionChanged = $derived($inputs.instruction.value.trim() !== job.instruction.trim());

	// A spec edited by hand in the Spec card would be thrown away by a rebuild, so the user decides whether it happens
	let rebuildSpec = $state(true);

	// The spec repeats the name as its title, so it goes along with the new name
	// A rebuilt spec takes as long as a compile, so saving a changed instruction takes that long too
	async function save(values: { name: string; instruction: string }) {
		await jobService.updateSpec(job.id, (spec) => cleanSpec({ ...spec, title: values.name }), {
			...values,
			rebuildSpec
		});
		await invalidate('app:job');
		rebuildSpec = true;
	}
</script>

<FormCard
	title="General"
	description="What the job does."
	dirty={form.isDirty()}
	saving={form.saving}
	onsubmit={() => form.submit(save)}
>
	<Field.Group>
		<FormInput label="Name" bind:input={$inputs.name} />
		<FormInput
			label="Instruction"
			labelFor="job-instruction"
			input={$inputs.instruction}
			description="The agent follows this text on every run."
		>
			<Textarea
				id="job-instruction"
				bind:value={$inputs.instruction.value}
				aria-invalid={!!$inputs.instruction.error}
				class="min-h-32"
			/>
		</FormInput>
		<!-- A main script keeps doing what the old instruction said until reflection or someone changes it -->
		{#if job.nextMode === 'scripted' && instructionChanged}
			<Alert.Root variant="warning">
				<WarningIcon />
				<Alert.Description>
					{#if job.selfImprove}
						This job runs as a script, which a new instruction doesn't change by itself. Reflection
						on the next run updates the main script to match, or change it right away on the
						<a href="/jobs/{job.id}/playbook" class="link-underline">Playbook</a> tab.
					{:else}
						This job runs as a script, which a new instruction doesn't change by itself, and it
						doesn't learn from its runs. Change the main script to match on the
						<a href="/jobs/{job.id}/playbook" class="link-underline">Playbook</a> tab.
					{/if}
				</Alert.Description>
			</Alert.Root>
		{/if}
		<!-- Only asked once the instruction changed, since saving anything else never touches the spec -->
		{#if canCompile && instructionChanged}
			<Field.Field orientation="horizontal">
				<Switch id="job-rebuild-spec" bind:checked={rebuildSpec} />
				<Field.Content>
					<Field.Label for="job-rebuild-spec">Rebuild the spec</Field.Label>
					<Field.Description>
						Compiles the goal, success criteria, inputs, outputs and side effects again from the new
						instruction, replacing the current ones. Turn it off to keep a spec you edited.
					</Field.Description>
				</Field.Content>
			</Field.Field>
		{/if}
	</Field.Group>
</FormCard>

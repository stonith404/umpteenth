<script lang="ts">
	import { invalidate } from '$app/navigation';
	import type { Job, Model, WorkspaceSettings } from '#lib/api/types.js';
	import FormCard from '#lib/components/form/form-card.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import ModelEffortSelect from '#lib/components/model-effort-select.svelte';
	import * as Field from '#lib/components/ui/field/index.js';
	import JobService from '#lib/services/job-service.js';
	import { inheritRole, modelAvailable } from '#lib/utils/effort-util.js';
	import { createForm } from '#lib/utils/form-util.js';
	import { z } from 'zod/v4';
	import LoadError from './load-error.svelte';

	let {
		job,
		models,
		modelsError = null,
		settings
	}: {
		job: Job;
		models: Model[];
		// Why the workspace's models could not be listed, which leaves the pickers read-only
		modelsError?: unknown;
		settings: WorkspaceSettings;
	} = $props();

	const jobService = new JobService();

	// An empty value clears the job's pick, so the role follows the workspace again
	const formSchema = z.object({
		modelId: z.string(),
		effort: z.string().max(32),
		utilityModelId: z.string(),
		utilityEffort: z.string().max(32),
		reflectionModelId: z.string(),
		reflectionEffort: z.string().max(32)
	});

	const form = createForm(formSchema, {
		modelId: job.modelId ?? '',
		effort: job.effort ?? '',
		utilityModelId: job.utilityModelId ?? '',
		utilityEffort: job.utilityEffort ?? '',
		reflectionModelId: job.reflectionModelId ?? '',
		reflectionEffort: job.reflectionEffort ?? ''
	});
	const inputs = form.inputs;

	async function save(values: z.infer<typeof formSchema>) {
		await jobService.update(job.id, values);
		await invalidate('app:job');
	}

	// Each role inherits the workspace default for it, and utility and reflection fall back to the job's agent model, as runs resolve them
	const workspaceAgent = $derived(
		inheritRole(settings.agentModelId, settings.agentEffort, { id: '', effort: '' })
	);
	const agent = $derived.by(() => {
		const picked = models.find((m) => m.id === $inputs.modelId.value);
		// Runs replace a disabled or unlisted model with the workspace's, together with the level picked for it
		if (picked && !modelAvailable(picked)) return workspaceAgent;
		return inheritRole($inputs.modelId.value, $inputs.effort.value, workspaceAgent);
	});

	const roles = $derived([
		{
			key: 'modelId',
			effortKey: 'effort',
			label: 'Agent',
			description: 'Drives the agent loop.',
			default: 'Workspace default',
			inherited: workspaceAgent
		},
		{
			key: 'utilityModelId',
			effortKey: 'utilityEffort',
			label: 'Utility',
			description:
				'Verifies results, answers ump llm and compiles the spec when the instruction changes.',
			default: settings.utilityModelId ? 'Workspace default' : 'Same as the agent model',
			inherited: inheritRole(settings.utilityModelId, settings.utilityEffort, agent)
		},
		{
			key: 'reflectionModelId',
			effortKey: 'reflectionEffort',
			label: 'Reflection',
			description: 'Turns runs into playbook updates.',
			default: settings.reflectionModelId ? 'Workspace default' : 'Same as the agent model',
			inherited: inheritRole(settings.reflectionModelId, settings.reflectionEffort, agent)
		}
	] as const);

	// The default names the model the role inherits, so the picker shows what runs without opening it
	function noneLabel(role: (typeof roles)[number]) {
		const model = models.find((m) => m.id === role.inherited.id);
		return model ? `${role.default} (${model.label || model.model})` : role.default;
	}
</script>

<FormCard
	title="Models"
	description="The models this job runs on, which follow the workspace defaults unless picked here."
	dirty={form.isDirty()}
	saving={form.saving}
	onsubmit={() => form.submit(save)}
>
	{#if modelsError}
		<LoadError title="Couldn't load the models" error={modelsError} />
	{/if}
	<!-- The pickers always show a choice, the workspace default included, so they are not marked optional -->
	<Field.Group>
		{#each roles as role (role.key)}
			<FormInput
				label={role.label}
				labelFor="job-{role.key}"
				input={$inputs[role.key]}
				optional={false}
				description={role.description}
			>
				<ModelEffortSelect
					id="job-{role.key}"
					{models}
					noneLabel={noneLabel(role)}
					inherited={role.inherited}
					disabled={!!modelsError}
					invalid={!!$inputs[role.key].error}
					bind:modelId={$inputs[role.key].value}
					bind:effort={$inputs[role.effortKey].value}
				/>
			</FormInput>
		{/each}
	</Field.Group>
</FormCard>

<script lang="ts">
	import type { Model, WorkspaceSettings, WorkspaceSettingsUpdate } from '#lib/api/types.js';
	import FormCard from '#lib/components/form/form-card.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import ModelEffortSelect from '#lib/components/model-effort-select.svelte';
	import * as Field from '#lib/components/ui/field/index.js';
	import { effortLabel } from '#lib/utils/effort-util.js';
	import { createForm } from '#lib/utils/form-util.js';
	import { z } from 'zod/v4';
	import ReadOnlyValues from './read-only-values.svelte';

	let {
		settings,
		models,
		readOnly = false,
		onSave
	}: {
		settings: WorkspaceSettings;
		models: Model[];
		// Shows the saved values as text, for members who may look but not change them
		readOnly?: boolean;
		onSave: (update: WorkspaceSettingsUpdate) => Promise<void>;
	} = $props();

	// An empty value is sent as-is, which the backend stores as "not set"
	const formSchema = z.object({
		agentModelId: z.string().max(200),
		utilityModelId: z.string().max(200),
		reflectionModelId: z.string().max(200),
		agentEffort: z.string().max(32),
		utilityEffort: z.string().max(32),
		reflectionEffort: z.string().max(32)
	});

	const form = createForm(formSchema, {
		agentModelId: settings.agentModelId ?? '',
		utilityModelId: settings.utilityModelId ?? '',
		reflectionModelId: settings.reflectionModelId ?? '',
		agentEffort: settings.agentEffort ?? '',
		utilityEffort: settings.utilityEffort ?? '',
		reflectionEffort: settings.reflectionEffort ?? ''
	});
	const inputs = form.inputs;

	// A role without a model of its own runs on the agent model, at its own level if it sets one
	const roles = [
		{
			key: 'agentModelId',
			effortKey: 'agentEffort',
			label: 'Agent',
			description: 'Drives the agent loop.',
			none: 'Not set'
		},
		{
			key: 'utilityModelId',
			effortKey: 'utilityEffort',
			label: 'Utility',
			description: 'Compiles jobs and verifies results.',
			none: 'Same as the agent model'
		},
		{
			key: 'reflectionModelId',
			effortKey: 'reflectionEffort',
			label: 'Reflection',
			description: 'Turns runs into playbook updates.',
			none: 'Same as the agent model'
		}
	] as const;

	// What utility and reflection run on without a model of their own
	const agent = $derived({ id: $inputs.agentModelId.value, effort: $inputs.agentEffort.value });

	// A role's model as the pickers name it, with its provider and effort level, or its bare ID when it was deleted since
	// A role without a model shows as empty, unless it sets a level for the model it inherits
	function modelName(role: (typeof roles)[number]) {
		const id = settings[role.key];
		const effort = settings[role.effortKey];
		const model = models.find((m) => m.id === id);
		const name = !id
			? role.none
			: model
				? `${model.label || model.model} · ${model.providerName}`
				: id;
		if (effort) return `${name} · ${effortLabel(effort)}`;
		return id ? name : null;
	}
</script>

<FormCard
	title="Default models"
	{readOnly}
	dirty={form.isDirty()}
	saving={form.saving}
	onsubmit={() => form.submit(onSave)}
>
	{#snippet description()}
		The models each role uses unless a job picks its own. Manage them under
		<a href="/settings/providers" class="underline underline-offset-3">Providers & models</a>.
	{/snippet}

	{#if readOnly}
		<!-- Model names are long, so phones list them one per row -->
		<ReadOnlyValues
			columns={3}
			class="grid-cols-1"
			items={roles.map((role) => ({
				label: role.label,
				value: modelName(role),
				empty: role.none
			}))}
		/>
	{:else}
		<Field.Group>
			{#each roles as role (role.key)}
				<FormInput
					label={role.label}
					labelFor="default-model-{role.key}"
					description={role.description}
					input={$inputs[role.key]}
				>
					<ModelEffortSelect
						id="default-model-{role.key}"
						{models}
						noneLabel={role.none}
						inherited={role.key === 'agentModelId' ? undefined : agent}
						invalid={!!$inputs[role.key].error}
						bind:modelId={$inputs[role.key].value}
						bind:effort={$inputs[role.effortKey].value}
					/>
				</FormInput>
			{/each}
		</Field.Group>
	{/if}
</FormCard>

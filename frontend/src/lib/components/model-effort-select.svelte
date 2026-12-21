<script lang="ts">
	import type { Model } from '#lib/api/types.js';
	import ModelSelect from '#lib/components/model-select.svelte';
	import { ButtonGroup } from '#lib/components/ui/button-group/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { effortLabel, modelEfforts, type RoleModel } from '#lib/utils/effort-util.js';
	import BrainIcon from 'phosphor-svelte/lib/Brain';
	import WarningIcon from 'phosphor-svelte/lib/Warning';

	let {
		models,
		modelId = $bindable(''),
		effort = $bindable(''),
		inherited = { id: '', effort: '' },
		id,
		noneLabel,
		invalid = false,
		disabled = false
	}: {
		models: Model[];
		// The picked model's ID and its effort level, empty to inherit or leave them to the provider
		modelId?: string;
		effort?: string;
		// The model and level the role runs on when no model is picked here, so the levels it offers are that model's
		inherited?: RoleModel;
		id?: string;
		// What picking no model means here, e.g. "Workspace default (Claude Sonnet)"
		noneLabel: string;
		invalid?: boolean;
		disabled?: boolean;
	} = $props();

	// bits-ui treats an empty value as "nothing selected", so the default level gets a sentinel of its own
	const DEFAULT = '__default__';

	const efforts = $derived(modelEfforts(models, modelId || inherited.id));

	// Without a model of its own, the role keeps the inherited level, which runs leave out when the inherited model doesn't accept it
	const inheritedEffort = $derived(
		!modelId && efforts.includes(inherited.effort) ? inherited.effort : ''
	);

	// A level the model no longer accepts stays visible, since runs leave it out until someone picks another
	// Nothing is known about a model missing from the list, such as when the models failed to load
	const unaccepted = $derived(
		effort !== '' &&
			!efforts.includes(effort) &&
			models.some((m) => m.id === (modelId || inherited.id))
	);

	// A level picked for one model means nothing to another, so picking a model resets it
	function pickModel(next: string) {
		if (next === modelId) return;
		modelId = next;
		effort = '';
	}
</script>

<!-- One control per role, with the level attached to the model it was picked for -->
<ButtonGroup class="w-full">
	<ModelSelect
		{id}
		{models}
		{noneLabel}
		{invalid}
		{disabled}
		class="min-w-0 flex-1"
		bind:value={() => modelId, pickModel}
	/>
	{#if efforts.length > 0 || effort}
		<Select.Root
			type="single"
			value={effort || DEFAULT}
			onValueChange={(next) => (effort = next === DEFAULT ? '' : next)}
			{disabled}
		>
			<Select.Trigger
				aria-label="Reasoning effort"
				title={unaccepted ? 'This model no longer accepts this level' : 'Reasoning effort'}
				class="shrink-0"
			>
				{#if unaccepted}
					<WarningIcon class="text-warning-foreground" />
				{:else}
					<BrainIcon class="text-muted-foreground" />
				{/if}
				{#if effort}
					<span>{effortLabel(effort)}</span>
				{:else}
					<span class="text-muted-foreground">
						{inheritedEffort ? effortLabel(inheritedEffort) : 'Default'}
					</span>
				{/if}
			</Select.Trigger>
			<Select.Content align="end">
				<Select.Group>
					<Select.GroupHeading>Reasoning effort</Select.GroupHeading>
					<Select.Item
						value={DEFAULT}
						label={inheritedEffort
							? `Default (${effortLabel(inheritedEffort)})`
							: 'Provider default'}
					/>
					{#each efforts as level (level)}
						<Select.Item value={level} label={effortLabel(level)} />
					{/each}
				</Select.Group>
			</Select.Content>
		</Select.Root>
	{/if}
</ButtonGroup>

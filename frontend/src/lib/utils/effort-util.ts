import type { Model } from '#lib/api/types.js';

// Names of the levels providers use, while a level this list doesn't know is shown as the provider spells it
const EFFORT_LABELS: Record<string, string> = {
	none: 'None',
	minimal: 'Minimal',
	low: 'Low',
	medium: 'Medium',
	high: 'High',
	xhigh: 'Extra high',
	max: 'Max'
};

export function effortLabel(effort: string) {
	return EFFORT_LABELS[effort] ?? effort;
}

// The levels of the picked model, none when no model is picked or the model takes none
export function modelEfforts(models: Model[], modelId: string | null | undefined) {
	return models.find((m) => m.id === modelId)?.efforts ?? [];
}

// Whether a model can be picked, while runs replace one that can't with the default
export function modelAvailable(model: Model) {
	return model.enabled && model.unlistedAt === null;
}

// A model a role runs on and its effort level, empty when unset
export type RoleModel = { id: string; effort: string };

// Resolves a role from its own pick and the model it inherits without one, as the backend does
// A level set with a model goes only with it, while a level set without one applies to the inherited model
export function inheritRole(
	id: string | null | undefined,
	effort: string | null | undefined,
	inherited: RoleModel
): RoleModel {
	if (id) return { id, effort: effort ?? '' };
	return { id: inherited.id, effort: effort || inherited.effort };
}

import type { JobSuggestion } from '#lib/api/types.js';
import JobService from '#lib/services/job-service.js';
import { tryCatch } from '#lib/utils/try-catch-util.js';

// The open suggestions of every job in the workspace, which the dashboard lists and the sidebar counts, so both always agree
class OpenSuggestions {
	items = $state.raw<JobSuggestion[]>([]);

	#jobService = new JobService();
	#requestSeq = 0;

	// A failed reload keeps the last list, since the suggestions only accompany a page's own content
	async refresh() {
		const seq = ++this.#requestSeq;
		const result = await tryCatch(this.#jobService.openSuggestions());
		if (result.error || seq !== this.#requestSeq) return;
		this.items = result.data;
	}
}

export const openSuggestions = new OpenSuggestions();

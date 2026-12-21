<script lang="ts">
	import type { Job, JobSuggestion } from '#lib/api/types.js';
	import SuggestionList from '#lib/components/jobs/suggestion-list.svelte';
	import * as Card from '#lib/components/ui/card/index.js';

	let { job, suggestions }: { job: Job; suggestions: JobSuggestion[] } = $props();
</script>

<section
	id="suggestions"
	class="flex scroll-mt-6 flex-col gap-4"
	aria-labelledby="suggestions-heading"
>
	<div class="flex flex-col gap-1">
		<h2 id="suggestions-heading" class="text-lg font-semibold">Suggestions</h2>
		<p class="text-muted-foreground text-sm">
			Reflection found changes only you can make. Nothing changes until you apply one, and the job
			follows its instruction as written meanwhile.
		</p>
	</div>

	<Card.Root>
		<Card.Content>
			<SuggestionList {suggestions} runsAsScript={job.nextMode === 'scripted' && job.selfImprove} />
		</Card.Content>
	</Card.Root>
</section>

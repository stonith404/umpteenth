import ImageService from '#lib/services/image-service.js';
import PlaybookService from '#lib/services/playbook-service.js';
import SettingsService from '#lib/services/settings-service.js';
import SystemService from '#lib/services/system-service.js';
import { tryCatch } from '#lib/utils/try-catch-util.js';
import type { PageLoad } from './$types';

// The workspace's default image seeds the Dockerfile template of jobs without a base image of their own
// One build is enough to know whether the page shows the builds table, so a job that never had a Dockerfile gets a calm page instead
export const load: PageLoad = async ({ params, fetch, depends }) => {
	depends('app:playbook');
	const [playbook, settings, builds, system] = await Promise.all([
		new PlaybookService(fetch).get(params.id),
		new SettingsService(fetch).get(),
		tryCatch(new ImageService(fetch).list(params.id, { page: 1, pageSize: 1 })),
		tryCatch(new SystemService(fetch).info())
	]);
	// A failed count must not take the page down, so the builds table shows instead and reports the error itself
	const hasBuilds = builds.error ? true : builds.data.total > 0;
	return {
		playbook,
		defaultImage: settings.defaultImage,
		hasBuilds,
		// A backend that can't be read is assumed to build images, so the page doesn't warn about something it doesn't know
		imageBuilds: system.data?.sandbox?.imageBuilds ?? true
	};
};

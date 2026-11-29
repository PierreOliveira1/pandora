import { afterEach, describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { mount, unmount } from 'svelte';
import UpdateNotice from './UpdateNotice.svelte';

let mounted: ReturnType<typeof mount> | null = null;

afterEach(async () => {
	if (mounted) {
		await unmount(mounted);
		mounted = null;
	}
	document.body.innerHTML = '';
});

function render(version: string, latestVersion?: string): void {
	const target = document.createElement('div');
	document.body.append(target);

	mounted = mount(UpdateNotice, {
		target,
		props: { version, latestVersion }
	});
}

describe('UpdateNotice', () => {
	it('shows how to update when a newer version exists', async () => {
		render('0.1.0', '0.2.0');

		await page.getByRole('button', { name: 'Update to 0.2.0' }).click();

		await expect.element(page.getByRole('heading', { name: 'Update Pandora' })).toBeVisible();
		await expect.element(page.getByText('pandora upgrade')).toBeVisible();
	});

	it('shows nothing to update when there is no newer version', async () => {
		render('0.1.0');

		await expect.element(page.getByRole('button', { name: /Update to/ })).not.toBeInTheDocument();
	});
});

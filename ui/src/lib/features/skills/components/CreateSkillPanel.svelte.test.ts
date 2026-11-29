import { afterEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { mount, unmount } from 'svelte';
import type { SkillView } from '../types.ts';
import CreateSkillPanel from './CreateSkillPanel.svelte';

let mounted: ReturnType<typeof mount> | null = null;

afterEach(async () => {
	if (mounted) {
		await unmount(mounted);
		mounted = null;
	}
	vi.unstubAllGlobals();
	document.body.innerHTML = '';
});

describe('CreateSkillPanel', () => {
	it('creating a skill shows where to write its instructions', async () => {
		const skill: SkillView = {
			name: 'release-notes',
			description: 'Draft release notes.',
			path: '/Users/pir/.local/share/pandora/skills/release-notes',
			clients: []
		};
		const oncreated = vi.fn();
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => Response.json({ skill, changes: [] }))
		);

		const target = document.createElement('div');
		document.body.append(target);
		mounted = mount(CreateSkillPanel, {
			target,
			props: {
				onclose: () => {},
				oncreated
			}
		});

		await page.getByRole('textbox', { name: 'Name' }).fill('release-notes');
		await page
			.getByRole('textbox', { name: 'Description' })
			.fill('Draft release notes from merged pull requests.');
		await page.getByRole('button', { name: 'Create skill' }).click();

		await expect
			.element(page.getByText('/Users/pir/.local/share/pandora/skills/release-notes/SKILL.md'))
			.toBeVisible();
		await expect.element(page.getByRole('button', { name: 'Done' })).toBeVisible();
		expect(oncreated).toHaveBeenCalledWith(skill);
	});
});

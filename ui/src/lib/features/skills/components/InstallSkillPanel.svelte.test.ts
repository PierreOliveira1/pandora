import { afterEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { mount, unmount } from 'svelte';
import type { SkillChange, SkillFetch, SkillOffer } from '../types.ts';
import InstallSkillPanel from './InstallSkillPanel.svelte';

let mounted: ReturnType<typeof mount> | null = null;

afterEach(async () => {
	if (mounted) {
		await unmount(mounted);
		mounted = null;
	}
	vi.unstubAllGlobals();
	document.body.innerHTML = '';
});

function offer(name: string, problem?: string): SkillOffer {
	return {
		name,
		description: `${name} description.`,
		path: `skills/${name}`,
		problem,
		files: [
			{ path: 'SKILL.md', size: 640, executable: false, script: false },
			{ path: 'scripts/run.sh', size: 312, executable: true, script: true },
			{ path: 'scripts/fill.py', size: 260, executable: false, script: true }
		],
		replaces: false
	};
}

function mountPanel(offers: SkillOffer[], oninstalled: (changes: SkillChange[]) => void): void {
	const target = document.createElement('div');
	document.body.append(target);
	const fetchResult: SkillFetch = {
		id: 'fetch-1',
		source: 'owner/repo',
		commit: 'b2c3d4e',
		skills: offers
	};

	vi.stubGlobal(
		'fetch',
		vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
			const path = String(input);
			if (path.endsWith('/api/skills/fetch')) {
				return Response.json(fetchResult);
			}
			if (path.endsWith('/api/skills/fetch/fetch-1/install')) {
				return Response.json({
					changes: [{ skill: offers[0].name, client: 'claude-code', action: 'added' }]
				});
			}
			throw new Error(`unexpected request ${path}`);
		})
	);

	mounted = mount(InstallSkillPanel, {
		target,
		props: {
			onclose: () => {},
			oninstalled
		}
	});
}

async function findSkills(): Promise<void> {
	await page.getByRole('textbox', { name: 'Source' }).fill('owner/repo');
	await page.getByRole('button', { name: 'Find skills' }).click();
	await expect.element(page.getByText('From owner/repo')).toBeVisible();
}

describe('InstallSkillPanel', () => {
	it('installing shows the files and installs only after confirming', async () => {
		const oninstalled = vi.fn();
		mountPanel([offer('release-notes')], oninstalled);
		const fetchMock = vi.mocked(fetch);

		await findSkills();
		await page.getByRole('button', { name: 'Show 3 files' }).click();
		await expect.element(page.getByText('scripts/run.sh')).toBeVisible();
		expect(page.getByText('script', { exact: true }).elements()).toHaveLength(2);
		expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith('/install'))).toBe(false);

		await page.getByRole('button', { name: 'Install 1 skill' }).click();
		await expect.poll(() => oninstalled.mock.calls.length).toBe(1);

		const installCall = fetchMock.mock.calls.find(([input]) =>
			String(input).endsWith('/api/skills/fetch/fetch-1/install')
		);
		expect(installCall).toBeDefined();
		const body = JSON.parse(String(installCall?.[1]?.body));
		expect(body.names).toEqual(['release-notes']);
	});

	it('a skill with a problem cannot be selected', async () => {
		mountPanel([offer('safe-skill'), offer('broken-skill', 'the description is empty')], vi.fn());

		await findSkills();

		await expect
			.element(page.getByRole('checkbox', { name: 'Select broken-skill' }))
			.toBeDisabled();
		await expect.element(page.getByRole('checkbox', { name: 'Select safe-skill' })).toBeChecked();
	});
});

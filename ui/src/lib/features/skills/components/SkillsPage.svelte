<script lang="ts">
	import { onMount } from 'svelte';
	import { errorMessage } from '#lib/shared/api/client.ts';
	import { Button, ConfirmDialog, Skeleton, showToast } from '#lib/shared/ui/index.ts';
	import {
		checkSkillUpdates,
		loadImportableSkills,
		loadSkills,
		removeSkill,
		syncSkills
	} from '../api.ts';
	import type { SkillChange, SkillImport, SkillUpdates, SkillView } from '../types.ts';
	import CreateSkillPanel from './CreateSkillPanel.svelte';
	import ImportSkillsPanel from './ImportSkillsPanel.svelte';
	import InstallSkillPanel from './InstallSkillPanel.svelte';
	import SkillRow from './SkillRow.svelte';
	import SkillUpdatesDialog from './SkillUpdatesDialog.svelte';

	let skills = $state<SkillView[]>([]);
	let importables = $state<SkillImport[]>([]);
	let loading = $state(true);
	let error = $state('');
	let syncing = $state(false);
	let checking = $state(false);
	let createOpen = $state(false);
	let installOpen = $state(false);
	let importOpen = $state(false);
	let updates = $state<SkillUpdates | null>(null);
	let removeTarget = $state<SkillView | null>(null);
	let removing = $state(false);
	let addMenuOpen = $state(false);
	let addMenu = $state<HTMLDivElement | null>(null);

	const validImportables = $derived(importables.filter((skill) => !skill.problem));
	const needsSync = $derived(
		skills.some((skill) =>
			skill.clients.some((client) => client.status === 'missing' || client.status === 'outdated')
		)
	);
	const removeMessage = $derived(
		removeTarget
			? `Remove ${removeTarget.name}? This deletes its folder and removes it from every AI client.`
			: ''
	);

	onMount(() => {
		void loadInitial();
	});

	async function loadInitial(): Promise<void> {
		loading = true;
		error = '';

		try {
			const [list, imports] = await Promise.all([
				loadSkills(),
				loadImportableSkills().catch((): SkillImport[] => [])
			]);
			skills = list;
			importables = imports;
		} catch (cause) {
			error = errorMessage(cause);
		} finally {
			loading = false;
		}
	}

	async function reload(): Promise<void> {
		try {
			const [list, imports] = await Promise.all([
				loadSkills(),
				loadImportableSkills().catch((): SkillImport[] => [])
			]);
			skills = list;
			importables = imports;
			error = '';
		} catch (cause) {
			showToast(errorMessage(cause), 'error');
		}
	}

	function changedSkillCount(changes: SkillChange[]): number {
		return new Set(
			changes
				.filter((change) => change.action !== 'skipped' && change.action !== 'conflict')
				.map((change) => change.skill)
		).size;
	}

	function plural(count: number): string {
		return count === 1 ? 'skill' : 'skills';
	}

	function openCreate(): void {
		addMenuOpen = false;
		createOpen = true;
	}

	function openInstall(): void {
		addMenuOpen = false;
		installOpen = true;
	}

	function created(): void {
		void reload();
	}

	function closeCreate(): void {
		createOpen = false;
		void reload();
	}

	function installed(changes: SkillChange[]): void {
		installOpen = false;
		const count = changedSkillCount(changes);
		showToast(`Installed ${count} ${plural(count)}`);
		void reload();
	}

	function imported(changes: SkillChange[]): void {
		importOpen = false;
		const count = changedSkillCount(changes);
		showToast(`Imported ${count} ${plural(count)}`);
		void reload();
	}

	function applied(changes: SkillChange[]): void {
		updates = null;
		const count = changedSkillCount(changes);
		showToast(`Updated ${count} ${plural(count)}`);
		void reload();
	}

	async function checkUpdates(): Promise<void> {
		if (checking) return;

		checking = true;
		addMenuOpen = false;
		try {
			const result = await checkSkillUpdates();
			if (result.updates.length === 0) {
				showToast('All skills are up to date');
			} else {
				updates = result;
			}
		} catch (cause) {
			showToast(errorMessage(cause), 'error');
		} finally {
			checking = false;
		}
	}

	async function syncNow(): Promise<void> {
		if (syncing) return;

		syncing = true;
		try {
			const changes = await syncSkills();
			const count = changedSkillCount(changes);
			showToast(`Synced ${count} ${plural(count)}`);
			await reload();
		} catch (cause) {
			showToast(errorMessage(cause), 'error');
		} finally {
			syncing = false;
		}
	}

	async function confirmRemove(): Promise<void> {
		const target = removeTarget;
		if (!target || removing) return;
		removing = true;
		try {
			await removeSkill(target.name);
			removeTarget = null;
			showToast(`Removed ${target.name}.`);
			await reload();
		} catch (cause) {
			removeTarget = null;
			showToast(errorMessage(cause), 'error');
		} finally {
			removing = false;
		}
	}

	function closeAddMenu(event: PointerEvent): void {
		if (!addMenuOpen) return;
		const target = event.target as Node | null;
		if (addMenu && target && addMenu.contains(target)) return;
		addMenuOpen = false;
	}

	function closeAddMenuOnEscape(event: KeyboardEvent): void {
		if (event.key === 'Escape') addMenuOpen = false;
	}
</script>

<svelte:window onpointerdown={closeAddMenu} onkeydown={closeAddMenuOnEscape} />

<div>
	<div class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
		<div class="min-w-0">
			<h1 class="text-2xl font-semibold tracking-tight">Skills</h1>
			<p class="mt-1 text-sm text-zinc-500">
				Skills you create or install here reach every AI client connected to Pandora.
			</p>
		</div>

		<div class="flex w-full gap-2 sm:w-auto">
			<div bind:this={addMenu} class="relative min-w-0 flex-1 sm:flex-none">
				<Button
					class="w-full sm:w-auto"
					aria-haspopup="menu"
					aria-expanded={addMenuOpen}
					onclick={() => (addMenuOpen = !addMenuOpen)}
				>
					Add skill
				</Button>
				{#if addMenuOpen}
					<div
						role="menu"
						class="absolute top-full left-0 z-30 mt-1 min-w-48 rounded-lg border border-zinc-200 bg-white p-1 shadow-lg sm:right-0 sm:left-auto dark:border-zinc-700 dark:bg-zinc-900"
					>
						<button
							type="button"
							role="menuitem"
							class="flex min-h-11 w-full items-center rounded-md px-3 text-left text-sm text-zinc-700 transition-colors hover:bg-zinc-100 focus-visible:ring-2 focus-visible:ring-violet-500 focus-visible:outline-none dark:text-zinc-200 dark:hover:bg-zinc-800"
							onclick={openInstall}
						>
							Install from a source
						</button>
						<button
							type="button"
							role="menuitem"
							class="flex min-h-11 w-full items-center rounded-md px-3 text-left text-sm text-zinc-700 transition-colors hover:bg-zinc-100 focus-visible:ring-2 focus-visible:ring-violet-500 focus-visible:outline-none dark:text-zinc-200 dark:hover:bg-zinc-800"
							onclick={openCreate}
						>
							Create a skill
						</button>
					</div>
				{/if}
			</div>
			<Button
				variant="ghost"
				class="w-full flex-1 sm:w-auto sm:flex-none"
				loading={checking}
				onclick={() => void checkUpdates()}
			>
				Check for updates
			</Button>
		</div>
	</div>

	{#if loading}
		<div
			class="mt-6 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"
		>
			{#each [0, 1, 2] as row (row)}
				<div class="border-b border-zinc-100 py-4 last:border-0 dark:border-zinc-800">
					<div class="flex items-center gap-3">
						<Skeleton class="h-5 w-40" />
						<Skeleton class="h-5 w-20 rounded-full" />
						<Skeleton class="ml-auto h-4 w-8" />
					</div>
					<Skeleton class="mt-2 h-4 w-3/4" />
					<Skeleton class="mt-3 h-5 w-52 rounded-full" />
				</div>
			{/each}
		</div>
	{:else if error}
		<div
			class="mt-6 rounded-xl border border-zinc-200 bg-white p-6 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"
		>
			<h2 class="text-xl font-semibold">Could not load skills</h2>
			<p class="mt-2 text-sm break-words text-zinc-500">{error}</p>
			<Button variant="secondary" icon="refresh" class="mt-4" onclick={() => void loadInitial()}>
				Try again
			</Button>
		</div>
	{:else}
		{#if validImportables.length > 0}
			<div
				class="mt-6 flex flex-col gap-3 rounded-xl border border-violet-200 bg-violet-50 px-4 py-3 sm:flex-row sm:items-center sm:justify-between dark:border-violet-500/30 dark:bg-violet-500/10"
			>
				<p class="text-sm text-violet-800 dark:text-violet-200">
					{importables.length}
					{importables.length === 1 ? 'skill' : 'skills'} in your AI clients are not in Pandora yet.
				</p>
				<Button variant="secondary" class="w-full sm:w-auto" onclick={() => (importOpen = true)}>
					Import
				</Button>
			</div>
		{/if}

		{#if needsSync}
			<div
				class="mt-4 flex flex-col gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 sm:flex-row sm:items-center sm:justify-between dark:border-amber-500/30 dark:bg-amber-500/10"
			>
				<p class="text-sm text-amber-800 dark:text-amber-300">
					Some AI clients have an old copy of your skills.
				</p>
				<Button
					variant="secondary"
					class="w-full sm:w-auto"
					loading={syncing}
					onclick={() => void syncNow()}
				>
					Sync now
				</Button>
			</div>
		{/if}

		{#if skills.length === 0}
			<div
				class="mt-6 rounded-xl border border-zinc-200 bg-white px-6 py-12 text-center shadow-sm dark:border-zinc-800 dark:bg-zinc-900"
			>
				<h2 class="text-xl font-semibold">No skills yet</h2>
				<p class="mx-auto mt-2 max-w-md text-sm text-zinc-500">
					Create a skill or install one from GitHub, any git address or a folder.
				</p>
				<div class="mt-5 flex flex-wrap justify-center gap-2">
					<Button variant="secondary" icon="plus" onclick={openCreate}>Create a skill</Button>
					<Button variant="secondary" onclick={openInstall}>Install from a source</Button>
				</div>
			</div>
		{:else}
			<div
				class="mt-6 overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-sm dark:border-zinc-800 dark:bg-zinc-900"
			>
				<ul>
					{#each skills as skill (skill.name)}
						<li class="border-b border-zinc-100 last:border-0 dark:border-zinc-800">
							<SkillRow {skill} onremove={() => (removeTarget = skill)} />
						</li>
					{/each}
				</ul>
			</div>
		{/if}
	{/if}
</div>

{#if createOpen}
	<CreateSkillPanel onclose={closeCreate} oncreated={created} />
{/if}

{#if installOpen}
	<InstallSkillPanel onclose={() => (installOpen = false)} oninstalled={installed} />
{/if}

{#if importOpen}
	<ImportSkillsPanel
		skills={importables}
		onclose={() => (importOpen = false)}
		onimported={imported}
	/>
{/if}

{#if updates}
	<SkillUpdatesDialog {updates} onclose={() => (updates = null)} onapplied={applied} />
{/if}

{#if removeTarget}
	<ConfirmDialog
		title="Remove skill"
		message={removeMessage}
		loading={removing}
		onclose={() => {
			if (!removing) removeTarget = null;
		}}
		onconfirm={() => void confirmRemove()}
	/>
{/if}

<svelte:head>
	<title>Skills · Pandora</title>
</svelte:head>

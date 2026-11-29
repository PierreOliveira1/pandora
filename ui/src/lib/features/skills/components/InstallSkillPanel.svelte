<script lang="ts">
	import { errorMessage } from '#lib/shared/api/client.ts';
	import { Button, Field, Panel, Pill, fieldClasses } from '#lib/shared/ui/index.ts';
	import { fetchSkills, installSkills } from '../api.ts';
	import type { SkillChange, SkillFetch, SkillOffer } from '../types.ts';

	let {
		onclose,
		oninstalled
	}: {
		onclose: () => void;
		oninstalled: (changes: SkillChange[]) => void;
	} = $props();

	const formId = $props.id();
	let step = $state<'source' | 'offers'>('source');
	let source = $state('');
	let version = $state('');
	let fetching = $state(false);
	let fetchError = $state('');
	let fetched = $state<SkillFetch | null>(null);
	let selected = $state<string[]>([]);
	let expanded = $state<string[]>([]);
	let installing = $state(false);
	let installError = $state('');

	const selectedCount = $derived(selected.length);
	const commit = $derived(fetched?.commit ? fetched.commit.slice(0, 7) : '');

	function isSelected(name: string): boolean {
		return selected.includes(name);
	}

	function isExpanded(name: string): boolean {
		return expanded.includes(name);
	}

	function toggleOffer(offer: SkillOffer): void {
		if (offer.problem) return;
		selected = isSelected(offer.name)
			? selected.filter((name) => name !== offer.name)
			: [...selected, offer.name];
	}

	function toggleFiles(name: string): void {
		expanded = isExpanded(name) ? expanded.filter((entry) => entry !== name) : [...expanded, name];
	}

	async function find(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		if (fetching) return;

		fetchError = '';
		if (!source.trim()) {
			fetchError = 'Enter a source.';
			return;
		}

		fetching = true;
		try {
			const result = await fetchSkills(source.trim(), version.trim() || undefined);
			fetched = result;
			const valid = result.skills.filter((offer) => !offer.problem);
			selected = valid.length === 1 ? [valid[0].name] : [];
			expanded = [];
			step = 'offers';
		} catch (cause) {
			fetchError = errorMessage(cause);
		} finally {
			fetching = false;
		}
	}

	async function install(): Promise<void> {
		if (!fetched || installing || selected.length === 0) return;

		installError = '';
		installing = true;
		try {
			const changes = await installSkills(fetched.id, selected);
			oninstalled(changes);
		} catch (cause) {
			installError = errorMessage(cause);
		} finally {
			installing = false;
		}
	}

	function back(): void {
		if (installing) return;
		installError = '';
		step = 'source';
	}
</script>

<Panel title="Install skills" {onclose}>
	{#if step === 'source'}
		<form id={formId} onsubmit={find} class="space-y-6" novalidate>
			<fieldset disabled={fetching} class="min-w-0 space-y-4 border-0 p-0">
				<Field label="Source" id={`${formId}-source`}>
					<input
						id={`${formId}-source`}
						bind:value={source}
						type="text"
						class={fieldClasses}
						placeholder="owner/repo, a git or https address, or a local folder"
						autocomplete="off"
						spellcheck="false"
					/>
				</Field>

				<Field label="Version (tag, branch or commit)" id={`${formId}-version`} hint="Optional.">
					<input
						id={`${formId}-version`}
						bind:value={version}
						type="text"
						class={fieldClasses}
						placeholder="v1.2.0"
						autocomplete="off"
						spellcheck="false"
					/>
				</Field>
			</fieldset>
			{#if fetchError}
				<p class="text-sm break-words text-red-600 dark:text-red-400">{fetchError}</p>
			{/if}
		</form>
	{:else}
		<div class="space-y-4">
			<div class="min-w-0">
				<p class="text-sm font-medium break-words text-zinc-700 dark:text-zinc-300">
					From {fetched?.source}
				</p>
				{#if commit}
					<p class="mt-0.5 font-mono text-xs text-zinc-500">commit {commit}</p>
				{/if}
			</div>

			<ul class="space-y-3">
				{#each fetched?.skills ?? [] as offer (offer.name)}
					<li class="rounded-xl border border-zinc-200 p-3 dark:border-zinc-700">
						<div class="flex items-start gap-3">
							<label
								class={[
									'flex min-h-11 min-w-0 flex-1 items-start gap-3',
									offer.problem ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'
								].join(' ')}
							>
								<input
									type="checkbox"
									checked={isSelected(offer.name)}
									disabled={Boolean(offer.problem)}
									class="mt-0.5 size-4 shrink-0 rounded border-zinc-300 accent-zinc-900 focus-visible:ring-2 focus-visible:ring-violet-500 dark:accent-zinc-100"
									aria-label={`Select ${offer.name}`}
									onchange={() => toggleOffer(offer)}
								/>
								<span class="min-w-0">
									<span class="block font-medium text-zinc-900 dark:text-zinc-100">
										{offer.name}
									</span>
									{#if offer.description}
										<span class="mt-0.5 block text-sm text-zinc-500">{offer.description}</span>
									{/if}
									{#if offer.replaces}
										<span class="mt-1 block text-xs text-zinc-500">
											replaces the version in your library
										</span>
									{/if}
									{#if offer.problem}
										<span class="mt-1 block text-xs break-words text-red-600 dark:text-red-400">
											{offer.problem}
										</span>
									{/if}
								</span>
							</label>
						</div>

						<div class="mt-2 flex flex-wrap items-center gap-2">
							<Button variant="ghost" class="min-h-11 px-2" onclick={() => toggleFiles(offer.name)}>
								{isExpanded(offer.name)
									? 'Hide files'
									: `Show ${offer.files.length} ${offer.files.length === 1 ? 'file' : 'files'}`}
							</Button>
						</div>

						{#if isExpanded(offer.name)}
							<ul class="mt-2 space-y-1 border-t border-zinc-100 pt-2 dark:border-zinc-800">
								{#each offer.files as file (file.path)}
									<li class="flex min-w-0 flex-wrap items-center gap-2">
										<code
											class="min-w-0 flex-1 font-mono text-xs break-all text-zinc-600 dark:text-zinc-300"
										>
											{file.path}
										</code>
										{#if file.script}
											<Pill tone="warning">script</Pill>
										{/if}
									</li>
								{/each}
							</ul>
						{/if}
					</li>
				{/each}
			</ul>

			<div
				class="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
			>
				Skills are instructions your AI follows, and scripts it may run. Install only from sources
				you trust.
			</div>

			{#if installError}
				<p class="text-sm break-words text-red-600 dark:text-red-400">{installError}</p>
			{/if}
		</div>
	{/if}

	{#snippet footer()}
		{#if step === 'source'}
			<Button variant="secondary" onclick={onclose} disabled={fetching}>Cancel</Button>
			<Button type="submit" form={formId} loading={fetching}>
				{fetching ? 'Fetching…' : 'Find skills'}
			</Button>
		{:else}
			<Button variant="ghost" onclick={back} disabled={installing}>Back</Button>
			<Button loading={installing} disabled={selectedCount === 0} onclick={() => void install()}>
				Install {selectedCount}
				{selectedCount === 1 ? 'skill' : 'skills'}
			</Button>
		{/if}
	{/snippet}
</Panel>

<script lang="ts">
	import { untrack } from 'svelte';
	import { errorMessage } from '#lib/shared/api/client.ts';
	import { Button, Dialog, Pill } from '#lib/shared/ui/index.ts';
	import { applySkillUpdates } from '../api.ts';
	import type { SkillChange, SkillFileChange, SkillUpdates } from '../types.ts';

	let {
		updates,
		onclose,
		onapplied
	}: {
		updates: SkillUpdates;
		onclose: () => void;
		onapplied: (changes: SkillChange[]) => void;
	} = $props();

	let selected = $state<string[]>(
		untrack(() => updates.updates.filter((update) => !update.problem).map((update) => update.name))
	);
	let applying = $state(false);
	let error = $state('');

	const selectedCount = $derived(selected.length);

	function isSelected(name: string): boolean {
		return selected.includes(name);
	}

	function toggle(name: string, problem: string | undefined): void {
		if (problem) return;
		selected = isSelected(name) ? selected.filter((entry) => entry !== name) : [...selected, name];
	}

	function changeLabel(change: SkillFileChange): string {
		if (change.change === 'added') return 'added';
		if (change.change === 'removed') return 'removed';
		return 'changed';
	}

	async function apply(): Promise<void> {
		if (applying || selected.length === 0) return;

		error = '';
		applying = true;
		try {
			const changes = await applySkillUpdates(updates.id, selected);
			onapplied(changes);
		} catch (cause) {
			error = errorMessage(cause);
		} finally {
			applying = false;
		}
	}
</script>

<Dialog title="Updates available" {onclose}>
	<div class="max-h-[70vh] space-y-4 overflow-y-auto pr-1">
		{#each updates.updates as update (update.name)}
			<div class="rounded-xl border border-zinc-200 p-3 dark:border-zinc-700">
				<div class="flex items-start gap-3">
					<label
						class={[
							'flex min-h-11 min-w-0 flex-1 items-start gap-3',
							update.problem ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'
						].join(' ')}
					>
						<input
							type="checkbox"
							checked={isSelected(update.name)}
							disabled={Boolean(update.problem)}
							class="mt-0.5 size-4 shrink-0 rounded border-zinc-300 accent-zinc-900 focus-visible:ring-2 focus-visible:ring-violet-500 dark:accent-zinc-100"
							aria-label={`Update ${update.name}`}
							onchange={() => toggle(update.name, update.problem)}
						/>
						<span class="min-w-0">
							<span class="block font-medium text-zinc-900 dark:text-zinc-100">
								{update.name}
							</span>
							<span class="mt-0.5 block font-mono text-xs break-all text-zinc-500">
								{update.source}
							</span>
							{#if update.from || update.to}
								<span class="mt-1 block font-mono text-xs text-zinc-500">
									{update.from ?? 'unknown'} → {update.to ?? 'unknown'}
								</span>
							{/if}
							{#if update.problem}
								<span class="mt-1 block text-xs break-words text-red-600 dark:text-red-400">
									{update.problem}
								</span>
							{/if}
						</span>
					</label>
				</div>

				<ul class="mt-2 space-y-1">
					{#each update.changes as change (change.path)}
						<li
							class="flex min-w-0 flex-wrap items-center gap-2 text-xs text-zinc-600 dark:text-zinc-300"
						>
							<span>{changeLabel(change)}</span>
							<code class="min-w-0 flex-1 font-mono break-all">{change.path}</code>
							{#if change.script}
								<Pill tone="warning">script</Pill>
							{/if}
						</li>
					{/each}
				</ul>

				{#if update.local_edits}
					<p
						class="mt-3 rounded-lg border border-amber-200 bg-amber-50 p-2 text-xs text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
					>
						Your edits to this skill will be replaced.
					</p>
				{/if}
			</div>
		{/each}

		<div
			class="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
		>
			Skills are instructions your AI follows, and scripts it may run. Install only from sources you
			trust.
		</div>

		{#if error}
			<p class="text-sm break-words text-red-600 dark:text-red-400">{error}</p>
		{/if}
	</div>

	{#snippet footer()}
		<Button variant="secondary" onclick={onclose} disabled={applying}>Cancel</Button>
		<Button loading={applying} disabled={selectedCount === 0} onclick={() => void apply()}>
			Update {selectedCount}
			{selectedCount === 1 ? 'skill' : 'skills'}
		</Button>
	{/snippet}
</Dialog>

<script lang="ts">
	import { errorMessage } from '#lib/shared/api/client.ts';
	import { Button, Panel } from '#lib/shared/ui/index.ts';
	import { importSkills } from '../api.ts';
	import type { SkillChange, SkillImport } from '../types.ts';

	let {
		skills,
		onclose,
		onimported
	}: {
		skills: SkillImport[];
		onclose: () => void;
		onimported: (changes: SkillChange[]) => void;
	} = $props();

	let selected = $state<string[]>([]);
	let importing = $state(false);
	let error = $state('');

	const selectedCount = $derived(selected.length);

	function isSelected(name: string): boolean {
		return selected.includes(name);
	}

	function toggle(skill: SkillImport): void {
		if (skill.problem) return;
		selected = isSelected(skill.name)
			? selected.filter((name) => name !== skill.name)
			: [...selected, skill.name];
	}

	async function submit(): Promise<void> {
		if (importing || selected.length === 0) return;

		error = '';
		importing = true;
		try {
			const changes = await importSkills(selected);
			onimported(changes);
		} catch (cause) {
			error = errorMessage(cause);
		} finally {
			importing = false;
		}
	}
</script>

<Panel title="Import skills" {onclose}>
	<div class="space-y-4">
		<ul class="space-y-2">
			{#each skills as skill (skill.name)}
				<li class="rounded-lg border border-zinc-200 p-3 dark:border-zinc-700">
					<label
						class={[
							'flex min-h-11 min-w-0 items-start gap-3',
							skill.problem ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'
						].join(' ')}
					>
						<input
							type="checkbox"
							checked={isSelected(skill.name)}
							disabled={Boolean(skill.problem)}
							class="mt-0.5 size-4 shrink-0 rounded border-zinc-300 accent-zinc-900 focus-visible:ring-2 focus-visible:ring-violet-500 dark:accent-zinc-100"
							aria-label={`Select ${skill.name}`}
							onchange={() => toggle(skill)}
						/>
						<span class="min-w-0">
							<span class="block font-medium text-zinc-900 dark:text-zinc-100">
								{skill.name}
							</span>
							{#if skill.description}
								<span class="mt-0.5 block text-sm text-zinc-500">{skill.description}</span>
							{/if}
							<span class="mt-1 block text-xs text-zinc-500">
								found in {skill.client}
							</span>
							<code class="mt-1 block font-mono text-xs break-all text-zinc-500">
								{skill.dir}
							</code>
							{#if skill.problem}
								<span class="mt-1 block text-xs break-words text-red-600 dark:text-red-400">
									{skill.problem}
								</span>
							{/if}
						</span>
					</label>
				</li>
			{/each}
		</ul>

		{#if error}
			<p class="text-sm break-words text-red-600 dark:text-red-400">{error}</p>
		{/if}
	</div>

	{#snippet footer()}
		<Button variant="secondary" onclick={onclose} disabled={importing}>Cancel</Button>
		<Button loading={importing} disabled={selectedCount === 0} onclick={() => void submit()}>
			Import {selectedCount}
			{selectedCount === 1 ? 'skill' : 'skills'}
		</Button>
	{/snippet}
</Panel>

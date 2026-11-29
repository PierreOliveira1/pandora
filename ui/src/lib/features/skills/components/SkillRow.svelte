<script lang="ts">
	import { ActionMenu, Icon, Pill, showToast } from '#lib/shared/ui/index.ts';
	import type { SkillDelivery, SkillView } from '../types.ts';

	type MenuItem = {
		id: string;
		label: string;
		tone?: 'default' | 'danger';
		onselect: () => void;
	};

	let {
		skill,
		onremove
	}: {
		skill: SkillView;
		onremove: () => void;
	} = $props();

	const conflictTitle = 'A skill with this name that Pandora did not create is already there';
	const menuItems = $derived.by((): MenuItem[] => [
		{ id: 'copy', label: 'Copy folder path', onselect: () => void copyPath() },
		{ id: 'remove', label: 'Remove', tone: 'danger', onselect: onremove }
	]);

	function deliveryTone(delivery: SkillDelivery): 'success' | 'warning' | 'danger' | 'neutral' {
		if (delivery.status === 'installed') return 'success';
		if (delivery.status === 'outdated') return 'warning';
		if (delivery.status === 'conflict') return 'danger';
		return 'neutral';
	}

	function deliveryLabel(delivery: SkillDelivery): string {
		if (delivery.status === 'outdated') return `${delivery.client} · needs sync`;
		if (delivery.status === 'conflict') return `${delivery.client} · conflict`;
		if (delivery.status === 'missing') return `${delivery.client} · missing`;
		return delivery.client;
	}

	async function copyPath(): Promise<void> {
		try {
			await navigator.clipboard.writeText(skill.path);
			showToast('Copied');
		} catch {
			showToast('Could not copy', 'error');
		}
	}
</script>

<div class="px-4 py-4 sm:px-5">
	<div class="flex items-start justify-between gap-3">
		<div class="min-w-0 flex-1">
			<div class="flex min-w-0 flex-wrap items-center gap-2">
				<span class="min-w-0 truncate font-medium text-zinc-900 dark:text-zinc-100">
					{skill.name}
				</span>
				{#if skill.source}
					<span
						class="inline-flex max-w-[18rem] min-w-0 items-center rounded-full bg-zinc-100 px-2 py-0.5 text-xs text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300"
						title={skill.source}
					>
						<span class="truncate font-mono">{skill.source}</span>
					</span>
				{:else}
					<Pill>created here</Pill>
				{/if}
				{#if skill.edited}
					<Pill tone="warning">edited</Pill>
				{/if}
				{#if skill.problem}
					<Pill tone="danger">invalid</Pill>
				{/if}
			</div>

			{#if skill.problem}
				<p class="mt-1 text-sm break-words text-red-600 dark:text-red-400">{skill.problem}</p>
			{:else if skill.description}
				<p class="mt-1 line-clamp-2 text-sm text-zinc-500">{skill.description}</p>
			{/if}

			<div class="mt-2 flex flex-wrap gap-1.5">
				{#each skill.clients as delivery (delivery.client)}
					<span title={delivery.status === 'conflict' ? conflictTitle : undefined}>
						<Pill tone={deliveryTone(delivery)}>
							{#if delivery.status === 'installed'}
								<Icon name="check" class="size-3" />
							{/if}
							{deliveryLabel(delivery)}
						</Pill>
					</span>
				{/each}
			</div>
		</div>

		<div class="-my-2 shrink-0">
			<ActionMenu label={`Actions for ${skill.name}`} items={menuItems} />
		</div>
	</div>
</div>

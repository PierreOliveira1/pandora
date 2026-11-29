<script lang="ts">
	import { tick } from 'svelte';
	import { errorMessage } from '#lib/shared/api/client.ts';
	import { Button, Field, Panel, fieldClasses, showToast } from '#lib/shared/ui/index.ts';
	import { createSkill } from '../api.ts';
	import type { SkillView } from '../types.ts';

	let {
		onclose,
		oncreated
	}: {
		onclose: () => void;
		oncreated: (skill: SkillView) => void;
	} = $props();

	const formId = $props.id();
	let name = $state('');
	let description = $state('');
	let errors = $state<Record<string, string>>({});
	let apiError = $state('');
	let submitting = $state(false);
	let created = $state<SkillView | null>(null);
	let panelBody = $state<HTMLElement | null>(null);

	const skillFilePath = $derived(created ? `${created.path.replace(/\/+$/, '')}/SKILL.md` : '');

	async function submit(event: SubmitEvent): Promise<void> {
		event.preventDefault();
		if (submitting || created) return;

		errors = {};
		apiError = '';
		const next: Record<string, string> = {};
		if (!name.trim()) next.name = 'Enter a name.';
		if (!description.trim()) next.description = 'Enter a description.';
		if (Object.keys(next).length > 0) {
			errors = next;
			return;
		}

		submitting = true;
		try {
			const response = await createSkill(name.trim(), description.trim());
			created = response.skill;
			oncreated(response.skill);
		} catch (cause) {
			apiError = errorMessage(cause);
			await tick();
			panelBody?.scrollTo({ top: panelBody.scrollHeight, behavior: 'smooth' });
		} finally {
			submitting = false;
		}
	}

	async function copyPath(): Promise<void> {
		try {
			await navigator.clipboard.writeText(skillFilePath);
			showToast('Copied');
		} catch {
			showToast('Could not copy', 'error');
		}
	}
</script>

<Panel title="Create a skill" {onclose} bind:body={panelBody}>
	{#if created}
		<div class="space-y-4">
			<p class="text-sm text-zinc-600 dark:text-zinc-300">
				Write the instructions in SKILL.md, then sync.
			</p>
			<div class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-start">
				<code
					class="min-w-0 flex-1 rounded-lg bg-zinc-100 px-3 py-2 font-mono text-xs break-all text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300"
				>
					{skillFilePath}
				</code>
				<Button
					variant="secondary"
					icon="copy"
					class="min-h-11 shrink-0 self-end px-3 sm:self-auto"
					onclick={() => void copyPath()}
				>
					Copy
				</Button>
			</div>
		</div>
	{:else}
		<form id={formId} onsubmit={submit} class="space-y-6" novalidate>
			<fieldset disabled={submitting} class="min-w-0 space-y-6 border-0 p-0">
				<Field
					label="Name"
					id={`${formId}-name`}
					error={errors.name}
					hint="Lowercase letters, digits and hyphens"
				>
					<input
						id={`${formId}-name`}
						bind:value={name}
						type="text"
						class={fieldClasses}
						placeholder="review-pr"
						autocomplete="off"
						spellcheck="false"
						aria-invalid={errors.name ? 'true' : undefined}
					/>
				</Field>

				<Field
					label="Description"
					id={`${formId}-description`}
					error={errors.description}
					hint="Say what the skill does and when the AI should use it"
				>
					<textarea
						id={`${formId}-description`}
						bind:value={description}
						class={`${fieldClasses} h-32 resize-y py-2`}
						placeholder="Review pull requests against the team checklist."
						aria-invalid={errors.description ? 'true' : undefined}></textarea>
				</Field>
			</fieldset>

			{#if apiError}
				<div
					class="rounded-lg border border-red-200 bg-red-50 p-3 text-sm break-words text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
				>
					{apiError}
				</div>
			{/if}
		</form>
	{/if}

	{#snippet footer()}
		{#if created}
			<Button onclick={onclose}>Done</Button>
		{:else}
			<Button variant="secondary" onclick={onclose} disabled={submitting}>Cancel</Button>
			<Button type="submit" form={formId} loading={submitting}>Create skill</Button>
		{/if}
	{/snippet}
</Panel>

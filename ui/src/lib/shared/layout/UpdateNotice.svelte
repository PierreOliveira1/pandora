<script lang="ts">
	import { Button, Dialog, Icon, showToast } from '#lib/shared/ui/index.ts';

	let {
		version,
		latestVersion
	}: {
		version: string;
		latestVersion?: string;
	} = $props();

	let open = $state(false);

	async function copyCommand(): Promise<void> {
		try {
			await navigator.clipboard.writeText('pandora upgrade');
			showToast('Copied');
		} catch {
			showToast('Could not copy', 'error');
		}
	}
</script>

{#if latestVersion}
	<button
		type="button"
		class="mt-1 flex min-h-11 w-full items-center gap-2 rounded-lg px-1 text-left text-sm font-medium text-violet-700 transition-colors hover:bg-violet-50 focus-visible:ring-2 focus-visible:ring-violet-500 focus-visible:outline-none dark:text-violet-300 dark:hover:bg-violet-500/10"
		onclick={() => (open = true)}
	>
		<Icon name="refresh" class="size-4 shrink-0" />
		<span class="min-w-0 truncate">Update to {latestVersion}</span>
	</button>

	{#if open}
		<Dialog title="Update Pandora" onclose={() => (open = false)}>
			<p class="text-sm text-zinc-600 dark:text-zinc-300">
				Pandora {latestVersion} is available. You have {version}.
			</p>

			<div class="mt-4 flex min-w-0 items-center gap-2">
				<code
					class="min-w-0 flex-1 overflow-x-auto rounded-lg bg-zinc-100 px-3 py-2 font-mono text-sm whitespace-nowrap text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300"
				>
					pandora upgrade
				</code>
				<Button
					variant="secondary"
					icon="copy"
					class="min-h-11 shrink-0 px-3"
					onclick={() => void copyCommand()}
				>
					Copy
				</Button>
			</div>

			<p class="mt-3 text-sm text-zinc-500">
				Run it in your terminal. Pandora replaces itself, restarts its daemon and updates your AI
				clients.
			</p>

			{#snippet footer()}
				<Button variant="secondary" onclick={() => (open = false)}>Close</Button>
			{/snippet}
		</Dialog>
	{/if}
{/if}

<script lang="ts">
	import { browser } from '$app/env';
	import { Heartbeat } from '#lib/heartbeat.js';
	import { getSSEContext } from '#lib/sse.svelte.js';
	import { isOnDeviceKiosk } from '#lib/slideNav.js';
	import { reloadOnBackendVersionChange } from '#lib/versionReload.svelte.js';
	import { onMount } from 'svelte';
	import { innerHeight, innerWidth } from 'svelte/reactivity/window';
	import Images from './components/Images.svelte';
	import Overlay from './components/Overlay.svelte';
	import { kioskStage } from './stage';

	const sse = getSSEContext();

	// Nothing covers a remote viewer's screen.
	const onDevice = browser && isOnDeviceKiosk(location.hostname);
	const stage = $derived(
		kioskStage(
			innerWidth.current ?? 0,
			innerHeight.current ?? 0,
			onDevice ? sse.kiosk?.margins : undefined
		)
	);

	$effect(() => {
		const root = document.documentElement;
		root.style.fontSize = `${stage.rootPx}px`;
		return () => root.style.removeProperty('font-size');
	});

	onMount(() => {
		const heartbeat = new Heartbeat();
		heartbeat.start();
		return () => heartbeat.stop();
	});

	// Reload onto the new bundle after a self-update swaps the binary.
	reloadOnBackendVersionChange(() => sse.kiosk?.version);
</script>

{#if sse.ready}
	<div
		data-testid="kiosk-stage"
		data-orientation={stage.portrait ? 'portrait' : 'landscape'}
		class="fixed overflow-hidden bg-black"
		style:inset={stage.inset}
	>
		<Images />
		<Overlay portrait={stage.portrait} rootPx={stage.rootPx} />
	</div>
{:else}
	<div class="h-screen w-screen overflow-hidden bg-black"></div>
{/if}

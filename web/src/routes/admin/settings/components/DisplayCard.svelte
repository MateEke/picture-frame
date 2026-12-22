<script lang="ts">
	import type { DisplayDto, MarginsDto } from '#lib/api/types.gen.js';
	import Field from './Field.svelte';
	import DeviceCombobox from './DeviceCombobox.svelte';
	import type { ValidationResult } from '../validate';
	import { eq } from '../utils';

	let {
		display = $bindable(),
		savedDisplay,
		outputs,
		activeOutput,
		rotationSupported,
		errors
	}: {
		display: DisplayDto;
		savedDisplay: DisplayDto;
		outputs: string[];
		activeOutput: string;
		rotationSupported: boolean;
		errors?: ValidationResult['display'];
	} = $props();

	const autoLabel = $derived(
		savedDisplay.output === '' && activeOutput ? `Auto (${activeOutput})` : 'Auto'
	);
	const notAttached = $derived(
		display.output !== '' && outputs.length > 0 && !outputs.includes(display.output)
	);

	// wlr-randr transform degrees (counter-clockwise, per Wayland); labels by
	// visible effect, confirmed on-device.
	const ROTATIONS = [
		{ value: 0, label: 'Landscape (0°)' },
		{ value: 90, label: 'Portrait, rotated left (90°)' },
		{ value: 180, label: 'Upside down (180°)' },
		{ value: 270, label: 'Portrait, rotated right (270°)' }
	];

	const EDGES: { key: keyof MarginsDto; label: string }[] = [
		{ key: 'top', label: 'Top' },
		{ key: 'right', label: 'Right' },
		{ key: 'bottom', label: 'Bottom' },
		{ key: 'left', label: 'Left' }
	];
</script>

<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
	<Field
		label="Backend"
		help="wlopm (default) toggles the panel via the compositor. vcgencmd is the legacy path."
		changed={display.backend !== savedDisplay.backend}
		onrevert={() => (display.backend = savedDisplay.backend)}
	>
		<select class="select" bind:value={display.backend} data-testid="setting-backend">
			{#each ['wlopm', 'vcgencmd'] as b (b)}
				<option value={b}>{b}</option>
			{/each}
		</select>
	</Field>
	{#if display.backend === 'wlopm'}
		<Field
			label="Wayland output"
			help="Display connector, e.g. HDMI-A-1 or DSI-1. Auto picks an attached screen. Other outputs are switched off."
			class="md:col-span-2"
			changed={display.output !== savedDisplay.output}
			onrevert={() => (display.output = savedDisplay.output)}
		>
			<div data-testid="setting-output">
				<DeviceCombobox bind:value={display.output} options={outputs} {autoLabel} />
			</div>
			{#if notAttached}
				<p class="text-warning-600-400 text-xs" data-testid="setting-output-hint">
					No display is attached to {display.output}.
				</p>
			{/if}
		</Field>
		<Field
			label="Rotation"
			help="Physical screen rotation, applied live. In portrait, portrait photos fill the screen and landscape photos pair up."
			class="md:col-span-2"
			changed={display.rotation !== savedDisplay.rotation}
			onrevert={() => (display.rotation = savedDisplay.rotation)}
		>
			<select
				class="select"
				bind:value={display.rotation}
				disabled={!rotationSupported}
				data-testid="setting-rotation"
			>
				{#each ROTATIONS as r (r.value)}
					<option value={r.value}>{r.label}</option>
				{/each}
			</select>
			{#if !rotationSupported}
				<p class="text-surface-500-400 text-xs" data-testid="setting-rotation-hint">
					Screen rotation requires an updated install. Rerun the install script to enable it.
				</p>
			{/if}
		</Field>
	{/if}
	<Field
		label="Screen margins"
		help="Space to leave empty on each side, in pixels, for example where a mat covers the screen."
		class="md:col-span-2"
		error={errors?.margins}
		changed={!eq(display.margins, savedDisplay.margins)}
		onrevert={() => (display.margins = $state.snapshot(savedDisplay.margins))}
	>
		<div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
			{#each EDGES as { key, label } (key)}
				<label class="label">
					<span class="label-text text-xs">{label}</span>
					<input
						class="input"
						type="number"
						min="0"
						step="1"
						inputmode="numeric"
						bind:value={display.margins[key]}
						onblur={() => (display.margins[key] ??= 0)}
						data-testid="setting-margin-{key}"
					/>
				</label>
			{/each}
		</div>
	</Field>
</div>

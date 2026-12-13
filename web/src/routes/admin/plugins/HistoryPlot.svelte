<script lang="ts">
	import type { HistoryLine, HistoryValueRange } from '#lib/historyChart.js';

	let {
		lines,
		mode,
		temperatureRange,
		humidityRange,
		hours
	}: {
		lines: HistoryLine[];
		mode: 'temperature' | 'humidity' | 'combined';
		temperatureRange: HistoryValueRange;
		humidityRange: HistoryValueRange;
		hours: number;
	} = $props();

	const chart = { width: 720, height: 240, inset: 36 };
	const range = $derived(mode === 'humidity' ? humidityRange : temperatureRange);

	function rowValue(valueRange: HistoryValueRange, row: number): string | null {
		if (!valueRange) return null;
		return (valueRange.max - row * ((valueRange.max - valueRange.min) / 4)).toFixed(1);
	}
</script>

<div class="overflow-x-auto">
	<svg
		viewBox={`0 0 ${chart.width} ${chart.height}`}
		class="w-full min-w-[34rem]"
		role="img"
		aria-label={mode === 'combined'
			? 'Combined temperature and humidity history'
			: `${mode} history`}
	>
		{#each [0, 1, 2, 3, 4] as row (row)}
			{@const y = chart.inset + row * ((chart.height - chart.inset * 2) / 4)}
			<line
				x1={chart.inset}
				x2={chart.width - chart.inset}
				y1={y}
				y2={y}
				stroke="currentColor"
				stroke-opacity="0.15"
			/>
			{#if mode === 'combined'}
				{@const temperature = rowValue(temperatureRange, row)}
				{@const humidity = rowValue(humidityRange, row)}
				{#if temperature !== null}
					<text x="0" y={y + 4} fill="currentColor" font-size="12">{temperature}°</text>
				{/if}
				{#if humidity !== null}
					<text x={chart.width} y={y + 4} text-anchor="end" fill="currentColor" font-size="12">
						{humidity}%
					</text>
				{/if}
			{:else if range}
				{@const value = rowValue(range, row)}
				<text x="0" y={y + 4} fill="currentColor" font-size="12">
					{value}{mode === 'temperature' ? '°' : '%'}
				</text>
			{/if}
		{/each}
		{#each lines as line (line.key)}
			<polyline
				points={line.points}
				fill="none"
				stroke={line.color}
				stroke-width="3"
				stroke-linecap="round"
				stroke-linejoin="round"
			/>
		{/each}
	</svg>
</div>
<p class="text-surface-500-400 text-xs">
	{#if mode === 'combined'}
		Temperature °C (left axis) · Humidity % (right axis)
	{:else}
		{mode === 'temperature' ? 'Temperature in °C' : 'Humidity in %'}
	{/if}
	· range: {hours}
	{hours === 1 ? 'hour' : 'hours'}
</p>

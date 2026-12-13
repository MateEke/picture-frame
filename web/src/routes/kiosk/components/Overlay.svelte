<script lang="ts">
	import { getSSEContext } from '#lib/sse.svelte.js';
	import {
		formatClockParts,
		formatMonthDay,
		formatWeekday,
		isSensorStale,
		resolveOutsideTemp
	} from '#lib/helpers.js';
	import { onMount } from 'svelte';
	import { weatherIconFor } from './weather-icons';
	import { overlayShiftPair } from './overlayShift';
	import { visualStyleCss } from '#lib/layoutDesigner.js';

	const sse = getSSEContext();

	const DEFAULT_LOCALE = 'en-US';
	const chartColors = ['#7dd3fc', '#fbbf24', '#a78bfa', '#f87171', '#4ade80', '#fb7185'];
	const frameChart = { width: 320, height: 100, inset: 8 };
	const defaultLayoutItems = {
		clock: { x: 15, y: 75 },
		readings: { x: 78, y: 75 },
		chart: { x: 85, y: 15 }
	};
	const defaultQuoteStyle = {
		font_family: 'sans',
		color: '#fff8f0',
		font_size: 1.25,
		position: { x: 50, y: 86 },
		tone: 'none',
		shadow: 'strong'
	};
	const defaultLayoutStyles = {
		clock: { color: '#fff8f0', tone: 'none', shadow: 'soft' },
		readings: { color: '#fff8f0', tone: 'none', shadow: 'soft' },
		chart: { color: '#fff8f0', tone: 'dark', shadow: 'soft' }
	};
	type HistorySample = { timestamp: string; source: string; label: string; value: number };
	type FrameLine = { key: string; label: string; color: string; points: string };
	let locale = $derived(sse.kiosk?.locale || DEFAULT_LOCALE);
	let timeZone = $derived(sse.kiosk?.timezone ?? '');
	let hideClockDate = $derived(sse.kiosk?.hide_clock_date ?? false);
	let layout = $derived(sse.kiosk?.layout || 'bottom');
	let layoutItems = $derived(sse.kiosk?.layout_items ?? defaultLayoutItems);
	let layoutStyles = $derived(sse.kiosk?.layout_styles ?? defaultLayoutStyles);
	let customLayout = $derived(!['bottom', 'top', 'left'].includes(layout));
	let quoteEnabled = $derived(sse.kiosk?.daily_quote ?? false);
	let quoteRefresh = $derived(sse.kiosk?.quote_refresh_seconds ?? 21600);
	let quoteStyle = $derived(sse.kiosk?.quote_style ?? defaultQuoteStyle);
	let quoteFontFamily = $derived(fontStack(quoteStyle.font_family));
	let temperatureChartEnabled = $derived(sse.kiosk?.temperature_chart ?? false);
	let configuredSensors = $derived(new Set(sse.kiosk?.sensors ?? []));
	let weatherEnabled = $derived(sse.kiosk?.weather ?? false);
	let labels = $derived(sse.kiosk?.labels ?? { outside: '', inside: '', humidity: '' });
	let showInsideTemp = $derived(configuredSensors.has('inside:temperature'));
	let showHumidity = $derived(configuredSensors.has('inside:humidity'));
	let showOutside = $derived(configuredSensors.has('outside:temperature') || weatherEnabled);
	let showReadings = $derived(showOutside || showInsideTemp || showHumidity);
	let showOverlay = $derived(
		!hideClockDate || showReadings || quoteEnabled || temperatureChartEnabled
	);

	let now = $state(new Date());
	let clock = $derived(formatClockParts(now, locale, timeZone));
	let weekday = $derived(formatWeekday(now, locale, timeZone));
	let monthDay = $derived(formatMonthDay(now, locale, timeZone));
	// Rem scales with resolution (layout.css), so px must be recomputed, not cached.
	let rootPx = $state(16);
	let portrait = $state(false);
	let quoteText = $state('');
	let quoteError = $state('');
	let chartSamples = $state<HistorySample[]>([]);
	let shift = $derived(overlayShiftPair(now, rootPx, portrait));
	let chartLines = $derived.by(() => buildFrameLines(chartSamples, now));

	function fontStack(family: string): string {
		switch (family) {
			case 'serif':
				return "Georgia, 'Times New Roman', serif";
			case 'classic':
				return "'Palatino Linotype', 'Book Antiqua', Palatino, serif";
			case 'monospace':
				return "ui-monospace, 'SFMono-Regular', Menlo, monospace";
			case 'google-sans':
				return "'Google Sans', Arial, sans-serif";
			case 'schibsted':
				return "'Schibsted Grotesk Variable', sans-serif";
			case 'rounded':
				return "'Trebuchet MS', 'Arial Rounded MT Bold', sans-serif";
			case 'condensed':
				return "'Arial Narrow', 'Roboto Condensed', sans-serif";
			default:
				return 'var(--font-sans)';
		}
	}

	onMount(() => {
		let timeout: ReturnType<typeof setTimeout>;

		const tick = () => {
			now = new Date();
			rootPx = parseFloat(getComputedStyle(document.documentElement).fontSize);
			portrait = matchMedia('(orientation: portrait)').matches;
			const msToNextMinute = 60_000 - (now.getSeconds() * 1000 + now.getMilliseconds());
			timeout = setTimeout(tick, msToNextMinute);
		};
		tick();

		return () => clearTimeout(timeout);
	});

	$effect(() => {
		if (!quoteEnabled) {
			quoteText = '';
			quoteError = '';
			return;
		}
		const refreshSeconds = quoteRefresh;
		let active = true;
		const refresh = async () => {
			try {
				const response = await fetch('/api/plugins/daily-quote/quote');
				if (!response.ok) throw new Error(`Quote service returned ${response.status}`);
				const result = (await response.json()) as { text?: string };
				if (!result.text) throw new Error('Quote service returned no text');
				if (active) {
					quoteText = result.text;
					quoteError = '';
				}
			} catch (error) {
				if (active) {
					quoteError = error instanceof Error ? error.message : 'Quote service unavailable';
					console.error('Daily quote plugin:', error);
				}
			}
		};
		void refresh();
		const timer = setInterval(refresh, Math.max(60, refreshSeconds) * 1000);
		return () => {
			active = false;
			clearInterval(timer);
		};
	});

	$effect(() => {
		if (!temperatureChartEnabled) {
			chartSamples = [];
			return;
		}
		let active = true;
		const refresh = async () => {
			try {
				const response = await fetch(
					'/api/plugins/temperature-history/history?hours=24&limit=120&kind=temperature'
				);
				if (!response.ok) throw new Error(`Temperature history returned ${response.status}`);
				const result = (await response.json()) as HistorySample[];
				if (active) chartSamples = result;
			} catch (error) {
				if (active) {
					console.error('Temperature history chart plugin:', error);
				}
			}
		};
		void refresh();
		const timer = setInterval(refresh, 5 * 60 * 1000);
		return () => {
			active = false;
			clearInterval(timer);
		};
	});

	function buildFrameLines(data: HistorySample[], currentTime: Date): FrameLine[] {
		const grouped: Record<string, HistorySample[]> = {};
		for (const sample of data) {
			const key = `${sample.source}:${sample.label}`;
			(grouped[key] ??= []).push(sample);
		}
		const values = data.map((sample) => sample.value);
		if (values.length === 0) return [];
		let min = Math.min(...values);
		let max = Math.max(...values);
		if (min === max) {
			min -= 1;
			max += 1;
		}
		const start = currentTime.getTime() - 24 * 60 * 60 * 1000;
		const plotWidth = frameChart.width - frameChart.inset * 2;
		const plotHeight = frameChart.height - frameChart.inset * 2;
		return Object.entries(grouped).map(([key, points], index) => {
			const coordinates = points.map((point) => {
				const x =
					frameChart.inset +
					((Date.parse(point.timestamp) - start) / (24 * 60 * 60 * 1000)) * plotWidth;
				const y =
					frameChart.height - frameChart.inset - ((point.value - min) / (max - min)) * plotHeight;
				return `${Math.max(frameChart.inset, Math.min(frameChart.width - frameChart.inset, x)).toFixed(1)},${y.toFixed(1)}`;
			});
			const source = points[0].source === 'internet' ? '' : ` · ${points[0].source}`;
			return {
				key,
				label: `${points[0].label}${source}`,
				color: chartColors[index % chartColors.length],
				points: coordinates.join(' ')
			};
		});
	}

	let insideTemp = $derived.by(() => {
		const reading = sse.sensors['inside:temperature'];
		return reading && !isSensorStale(reading.timestamp) ? reading.value.toFixed(1) : '--';
	});
	let humidity = $derived.by(() => {
		const reading = sse.sensors['inside:humidity'];
		return reading && !isSensorStale(reading.timestamp) ? reading.value.toFixed(0) : '--';
	});

	let outsideTemp = $derived(resolveOutsideTemp(sse.sensors, sse.weather));

	let weatherIcon = $derived(weatherIconFor(sse.weather?.icon_code ?? '01d'));
</script>

{#if showOverlay}
	<div
		data-testid="kiosk-overlay"
		class={[
			'pointer-events-none fixed flex text-kiosk-fg text-shadow-lg/30',
			customLayout
				? 'inset-0'
				: layout === 'top'
					? 'inset-x-0 top-0 items-start justify-between bg-linear-to-b from-black/30 to-transparent px-15 pt-12 pb-33 portrait:flex-col portrait:items-start portrait:gap-12'
					: layout === 'left'
						? 'inset-y-0 left-0 w-1/2 flex-col items-start justify-center gap-8 bg-linear-to-r from-black/35 to-transparent px-10 py-12 portrait:w-full portrait:gap-6'
						: 'inset-x-0 bottom-0 items-end justify-between bg-linear-to-b from-transparent to-black/30 px-15 pt-33 pb-12 portrait:flex-col portrait:items-start portrait:gap-12'
		]}
	>
		{#if !hideClockDate}
			<div
				data-testid="kiosk-clock-block"
				class={customLayout ? 'absolute' : ''}
				style={customLayout
					? `left:${layoutItems.clock.x}%;top:${layoutItems.clock.y}%;transform:translate(-50%,-50%);${visualStyleCss(layoutStyles.clock)}`
					: layout === 'left'
						? visualStyleCss(layoutStyles.clock)
						: `transform: ${shift.lead};${visualStyleCss(layoutStyles.clock)}`}
			>
				<div
					data-testid="kiosk-clock"
					class="flex items-baseline text-[7rem] leading-none font-medium tabular-nums"
				>
					<span>{clock.hours}</span>
					<span class="-mx-1 normal-nums">{clock.separator}</span>
					<span>{clock.minutes}</span>
					{#if clock.period}
						<span
							class={[
								'text-5xl font-semibold tracking-widest',
								clock.periodFirst ? 'order-first mr-2' : 'ml-2'
							]}
						>
							{clock.period}
						</span>
					{/if}
				</div>
				<div class="mt-5 mb-4.5 h-0.5 w-16 bg-kiosk-fg/80 shadow-xs/50"></div>
				<div
					data-testid="kiosk-date"
					class="text-3xl font-semibold tracking-widest uppercase opacity-94"
				>
					{weekday} <span class="opacity-60">·</span>
					{monthDay}
				</div>
			</div>
		{/if}

		{#if showReadings}
			<div
				data-testid="kiosk-readings"
				class={[
					'flex gap-9 text-right',
					customLayout
						? 'absolute ml-0 -translate-x-1/2 -translate-y-1/2 text-left'
						: layout === 'left'
							? 'ml-0 flex-col items-start gap-6 text-left'
							: 'ml-auto portrait:ml-0 portrait:text-left'
				]}
				style={customLayout
					? `left:${layoutItems.readings.x}%;top:${layoutItems.readings.y}%;${visualStyleCss(layoutStyles.readings)}`
					: layout === 'left'
						? visualStyleCss(layoutStyles.readings)
						: `transform: ${shift.trail};${visualStyleCss(layoutStyles.readings)}`}
			>
				{#if showOutside}
					<div class="min-w-60 portrait:min-w-0">
						<div
							class="flex items-baseline justify-end gap-4 text-5xl font-normal portrait:justify-start"
						>
							{#if weatherEnabled}
								<img
									src={weatherIcon}
									alt=""
									data-testid="kiosk-weather-icon"
									class="-my-5 h-22 w-22 self-center drop-shadow-lg/60"
								/>
							{/if}
							<span data-testid="kiosk-temp-outside">{outsideTemp}°</span>
						</div>
						{#if labels.outside}
							<!-- Portrait: offset past the icon (w-22 + gap-4) so the label sits under the temp. -->
							<div
								data-testid="kiosk-label-outside"
								class="cluster-label {weatherEnabled ? 'portrait:ml-26' : ''}"
							>
								{labels.outside}
							</div>
						{/if}
					</div>
				{/if}
				{#if showInsideTemp}
					<div class="min-w-32 portrait:min-w-0">
						<div data-testid="kiosk-temp-inside" class="text-5xl font-normal">{insideTemp}°</div>
						{#if labels.inside}
							<div data-testid="kiosk-label-inside" class="cluster-label">
								{labels.inside}
							</div>
						{/if}
					</div>
				{/if}
				{#if showHumidity}
					<div class="min-w-30 portrait:min-w-0">
						<div class="text-5xl font-normal">{humidity}%</div>
						{#if labels.humidity}
							<div data-testid="kiosk-label-humidity" class="cluster-label">
								{labels.humidity}
							</div>
						{/if}
					</div>
				{/if}
			</div>
		{/if}
		{#if quoteEnabled && (quoteText || quoteError)}
			<div
				data-testid="kiosk-daily-quote"
				class="pointer-events-none fixed z-10 max-w-[70vw] -translate-x-1/2 -translate-y-1/2 text-center font-medium"
				style={`left:${quoteStyle.position.x}%;top:${quoteStyle.position.y}%;font-family:${quoteFontFamily};font-size:${quoteStyle.font_size}rem;${visualStyleCss(quoteStyle)}`}
			>
				{quoteText || 'Daily quote unavailable'}
			</div>
		{/if}
		{#if temperatureChartEnabled && chartLines.length > 0}
			<div
				data-testid="kiosk-temperature-chart"
				class={[
					'pointer-events-none fixed z-10 rounded-xl bg-black/35 px-4 py-3 text-kiosk-fg shadow-lg/20 backdrop-blur-sm',
					customLayout
						? '-translate-x-1/2 -translate-y-1/2'
						: layout === 'top' || layout === 'left'
							? 'right-8 bottom-8'
							: 'top-8 right-8'
				]}
				style={`${customLayout ? `left:${layoutItems.chart.x}%;top:${layoutItems.chart.y}%;` : ''}${visualStyleCss(layoutStyles.chart)}`}
			>
				<div class="mb-1 text-xs font-semibold tracking-wider uppercase opacity-80">
					Temperature · 24h
				</div>
				<svg
					viewBox={`0 0 ${frameChart.width} ${frameChart.height}`}
					class="h-20 w-64"
					role="img"
					aria-label="Last 24 hours of temperature readings"
				>
					<line
						x1={frameChart.inset}
						x2={frameChart.width - frameChart.inset}
						y1={frameChart.height / 2}
						y2={frameChart.height / 2}
						stroke="currentColor"
						stroke-opacity="0.2"
					/>
					{#each chartLines as line (line.key)}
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
				<div class="flex flex-wrap gap-x-3 gap-y-1 text-[0.65rem] opacity-80">
					{#each chartLines as line (line.key)}
						<span class="flex items-center gap-1">
							<span class="size-1.5 rounded-full" style={`background-color:${line.color}`}></span>
							{line.label}
						</span>
					{/each}
				</div>
			</div>
		{/if}
	</div>
{/if}

<style lang="postcss">
	@reference "tailwindcss";
	.cluster-label {
		@apply mt-1.5 text-sm font-medium tracking-wider uppercase opacity-80;
	}
</style>

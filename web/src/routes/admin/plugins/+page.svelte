<script lang="ts">
	import { Switch } from '@skeletonlabs/skeleton-svelte';
	import { onMount, untrack } from 'svelte';
	import type { PluginDto } from '#lib/api/types.gen.js';
	import { getSSEContext } from '#lib/sse.svelte.js';
	import { toaster } from '#lib/toaster.js';
	import HistoryPlot from './HistoryPlot.svelte';
	import {
		buildHistoryLines,
		historySampleKind,
		historySeriesKey,
		historyValueRange,
		samplesForSensorComparison,
		type HistoryKind,
		type HistorySample
	} from '#lib/historyChart.js';
	import { magneticSnap, visualStyleCss } from '#lib/layoutDesigner.js';
	import { filterPlugins } from '#lib/pluginFilters.js';

	const sse = getSSEContext();
	type Plugin = PluginDto;

	type Sample = HistorySample;
	type HistorySource = {
		key: string;
		kind: HistoryKind;
		source: string;
		label: string;
	};

	type ElementPosition = { x: number; y: number };
	type LayoutItems = {
		clock: ElementPosition;
		readings: ElementPosition;
		chart: ElementPosition;
	};
	type LayoutItemName = keyof LayoutItems | 'quote';
	type ElementVisualStyle = { color: string; tone: string; shadow: string };
	type LayoutStyles = {
		clock: ElementVisualStyle;
		readings: ElementVisualStyle;
		chart: ElementVisualStyle;
	};
	type QuoteStyle = ElementVisualStyle;

	const colors = ['#7dd3fc', '#fbbf24', '#a78bfa', '#f87171', '#4ade80', '#fb7185'];
	const defaultLayoutItems: LayoutItems = {
		clock: { x: 15, y: 75 },
		readings: { x: 78, y: 75 },
		chart: { x: 85, y: 15 }
	};
	const defaultLayoutStyles: LayoutStyles = {
		clock: { color: '#fff8f0', tone: 'none', shadow: 'soft' },
		readings: { color: '#fff8f0', tone: 'none', shadow: 'soft' },
		chart: { color: '#fff8f0', tone: 'dark', shadow: 'soft' }
	};
	const freshLayoutItems = (): LayoutItems => ({
		clock: { ...defaultLayoutItems.clock },
		readings: { ...defaultLayoutItems.readings },
		chart: { ...defaultLayoutItems.chart }
	});
	const freshLayoutStyles = (): LayoutStyles => ({
		clock: { ...defaultLayoutStyles.clock },
		readings: { ...defaultLayoutStyles.readings },
		chart: { ...defaultLayoutStyles.chart }
	});
	const layoutElementLabels: { key: LayoutItemName; label: string }[] = [
		{ key: 'clock', label: 'Clock and date' },
		{ key: 'readings', label: 'Sensor readings' },
		{ key: 'chart', label: 'Temperature chart' },
		{ key: 'quote', label: 'Daily quote' }
	];
	const presets: Record<
		string,
		{
			label: string;
			position: string;
			items: LayoutItems;
			quotePosition: ElementPosition;
			styles: LayoutStyles;
			quoteStyle: QuoteStyle;
		}
	> = {
		bottom: {
			label: 'Classic · default',
			position: 'bottom',
			items: freshLayoutItems(),
			quotePosition: { x: 50, y: 86 },
			styles: freshLayoutStyles(),
			quoteStyle: { color: '#fff8f0', tone: 'none', shadow: 'strong' }
		},
		top: {
			label: 'Top focus',
			position: 'top',
			items: { clock: { x: 24, y: 17 }, readings: { x: 78, y: 18 }, chart: { x: 85, y: 84 } },
			quotePosition: { x: 50, y: 57 },
			styles: freshLayoutStyles(),
			quoteStyle: { color: '#fff8f0', tone: 'none', shadow: 'strong' }
		},
		left: {
			label: 'Side gallery',
			position: 'left',
			items: { clock: { x: 16, y: 34 }, readings: { x: 17, y: 74 }, chart: { x: 84, y: 18 } },
			quotePosition: { x: 66, y: 63 },
			styles: freshLayoutStyles(),
			quoteStyle: { color: '#fff8f0', tone: 'dark', shadow: 'strong' }
		},
		cinematic: {
			label: 'Cinematic',
			position: 'cinematic',
			items: { clock: { x: 18, y: 18 }, readings: { x: 80, y: 20 }, chart: { x: 84, y: 83 } },
			quotePosition: { x: 50, y: 53 },
			styles: {
				clock: { color: '#fff8f0', tone: 'none', shadow: 'strong' },
				readings: { color: '#fff8f0', tone: 'dark', shadow: 'strong' },
				chart: { color: '#fff8f0', tone: 'dark', shadow: 'soft' }
			},
			quoteStyle: { color: '#fff3d6', tone: 'dark', shadow: 'strong' }
		},
		gallery: {
			label: 'Gallery',
			position: 'gallery',
			items: { clock: { x: 17, y: 81 }, readings: { x: 82, y: 81 }, chart: { x: 84, y: 17 } },
			quotePosition: { x: 50, y: 24 },
			styles: {
				clock: { color: '#ffffff', tone: 'dark', shadow: 'soft' },
				readings: { color: '#ffffff', tone: 'dark', shadow: 'soft' },
				chart: { color: '#ffffff', tone: 'dark', shadow: 'soft' }
			},
			quoteStyle: { color: '#ffffff', tone: 'dark', shadow: 'strong' }
		},
		minimal: {
			label: 'Minimal',
			position: 'minimal',
			items: { clock: { x: 18, y: 82 }, readings: { x: 80, y: 82 }, chart: { x: 83, y: 18 } },
			quotePosition: { x: 50, y: 34 },
			styles: {
				clock: { color: '#fff8f0', tone: 'none', shadow: 'soft' },
				readings: { color: '#fff8f0', tone: 'none', shadow: 'soft' },
				chart: { color: '#fff8f0', tone: 'cool', shadow: 'soft' }
			},
			quoteStyle: { color: '#fff8f0', tone: 'none', shadow: 'strong' }
		}
	};
	let plugins = $state<Plugin[]>([]);
	let expandedPlugins = $state<Record<string, boolean>>({});
	let samples = $state<Sample[]>([]);
	let hiddenSources = $state<string[]>([]);
	let selectedHours = $state('24');
	let historyChartMode = $state<'combined' | 'separate'>('combined');
	let compareSensor = $state('');
	let quoteURL = $state('');
	let quoteJSONPath = $state('');
	let quoteRefresh = $state('6h');
	let quoteFontFamily = $state('sans');
	let quoteColor = $state('#fff8f0');
	let quoteFontSize = $state(1.25);
	let quoteTone = $state('none');
	let quoteShadow = $state('strong');
	let quotePosition = $state<ElementPosition>({ x: 50, y: 86 });
	let layoutPosition = $state('bottom');
	let layoutItems = $state<LayoutItems>(freshLayoutItems());
	let layoutStyles = $state<LayoutStyles>(freshLayoutStyles());
	let layoutPreview = $state<HTMLDivElement>();
	let draggingItem: LayoutItemName | null = null;
	let selectedDesignItem = $state<LayoutItemName>('clock');
	let snapGuides = $state<{ x: number | null; y: number | null }>({ x: null, y: null });
	let heldSnap = { x: null as number | null, y: null as number | null };
	let layoutElements = $derived(
		layoutElementLabels.map(({ key, label }) => ({ key, label, item: getElementPosition(key) }))
	);
	let currentPhotoNames = $derived(sse.image?.names ?? []);
	let previewAspect = $derived(sse.screenAspect ?? 16 / 9);
	const selectedVisualStyle = $derived(
		selectedDesignItem === 'quote' ? quoteVisualStyle() : layoutStyles[selectedDesignItem]
	);
	let retentionDays = $state(7);
	let showChartOnFrame = $state(false);
	let loading = $state(true);
	let saving = $state(false);
	let historyLoading = $state(false);
	let error = $state('');
	let searchQuery = $state('');
	let selectedCategory = $state('all');
	let selectedStatus = $state<'all' | 'active' | 'inactive'>('all');

	const history = $derived(plugins.find((plugin) => plugin.id === 'temperature-history'));
	const categories = $derived([...new Set(plugins.map((plugin) => plugin.category))].sort());
	const filteredPlugins = $derived(
		filterPlugins(plugins, {
			query: searchQuery,
			category: selectedCategory,
			status: selectedStatus
		})
	);
	const sourceOptions = $derived.by(() => {
		const options: Record<string, HistorySource> = {};
		for (const sample of samples) {
			const kind = historySampleKind(sample);
			const key = historySeriesKey(kind, sample.source, sample.label);
			const kindLabel = kind === 'temperature' ? 'Temperature' : 'Humidity';
			const sourceLabel =
				sample.source === 'internet' ? 'Internet' : `${sample.label} · ${sample.source}`;
			options[key] = {
				key,
				kind,
				source: sample.source,
				label: `${kindLabel} · ${sourceLabel}`
			};
		}
		return Object.values(options);
	});
	const comparisonOptions = $derived(
		sourceOptions.filter((option) => option.kind === 'temperature' && option.source !== 'internet')
	);
	const chartSamples = $derived.by(() => {
		return samplesForSensorComparison(samples, compareSensor);
	});
	const chartSources = $derived(
		sourceOptions.filter(
			(option) =>
				!compareSensor ||
				option.kind === 'humidity' ||
				option.source === 'internet' ||
				option.key === compareSensor
		)
	);
	const colorBySeries = $derived.by(() =>
		Object.fromEntries(
			sourceOptions.map((option, index) => [option.key, colors[index % colors.length]])
		)
	);
	const lines = $derived(
		buildHistoryLines(chartSamples, Number(selectedHours), hiddenSources, colorBySeries)
	);
	const temperatureLines = $derived(lines.filter((line) => line.kind === 'temperature'));
	const humidityLines = $derived(lines.filter((line) => line.kind === 'humidity'));
	const temperatureRange = $derived(historyValueRange(chartSamples, 'temperature', hiddenSources));
	const humidityRange = $derived(historyValueRange(chartSamples, 'humidity', hiddenSources));

	onMount(() => {
		void loadPlugins();
	});

	$effect(() => {
		if (!history?.installed || !history.enabled) {
			samples = [];
			return;
		}
		const hours = Number(selectedHours);
		let active = true;
		const refresh = async () => {
			historyLoading = true;
			try {
				const result = await request<Sample[]>(
					`/api/plugins/temperature-history/history?hours=${hours}&limit=120`
				);
				if (active) {
					samples = result;
					const currentCompareSensor = untrack(() => compareSensor);
					if (
						currentCompareSensor &&
						!result.some(
							(sample) =>
								historySampleKind(sample) === 'temperature' &&
								sample.source !== 'internet' &&
								historySeriesKey(historySampleKind(sample), sample.source, sample.label) ===
									currentCompareSensor
						)
					) {
						compareSensor = '';
					}
					error = '';
				}
			} catch (reason) {
				if (active) error = errorText(reason);
			} finally {
				if (active) historyLoading = false;
			}
		};
		void refresh();
		const timer = setInterval(refresh, 60_000);
		return () => {
			active = false;
			clearInterval(timer);
		};
	});

	async function request<T>(url: string, init?: RequestInit): Promise<T> {
		const response = await fetch(url, {
			...init,
			headers: { 'Content-Type': 'application/json', ...init?.headers }
		});
		const body = await response.json();
		if (!response.ok) {
			throw new Error(body.detail ?? `Server returned ${response.status}`);
		}
		return body;
	}

	function errorText(reason: unknown): string {
		return reason instanceof Error ? reason.message : 'Unexpected plugin error';
	}

	async function loadPlugins() {
		loading = true;
		error = '';
		try {
			setPlugins(await request<Plugin[]>('/api/plugins'));
		} catch (reason) {
			error = errorText(reason);
		} finally {
			loading = false;
		}
	}

	function setPlugins(next: Plugin[]) {
		plugins = next;
		setLayoutSettings(next.find((plugin) => plugin.id === 'layout'));
		setQuoteSettings(next.find((plugin) => plugin.id === 'daily-quote'));
		setHistorySettings(next.find((plugin) => plugin.id === 'temperature-history'));
	}

	function setLayoutSettings(plugin: Plugin | undefined) {
		layoutPosition = plugin?.position ?? 'bottom';
		layoutItems = plugin?.items ?? freshLayoutItems();
		layoutStyles = plugin?.styles ?? freshLayoutStyles();
	}

	function setQuoteSettings(plugin: Plugin | undefined) {
		quoteURL = plugin?.url ?? '';
		quoteJSONPath = plugin?.json_path ?? '';
		quoteRefresh = plugin?.refresh ?? '6h';
		quoteFontFamily = plugin?.font_family ?? 'sans';
		quoteColor = plugin?.color ?? '#fff8f0';
		quoteFontSize = plugin?.font_size ?? 1.25;
		quoteTone = plugin?.tone ?? 'none';
		quoteShadow = plugin?.shadow ?? 'strong';
		quotePosition = plugin?.quote_position ?? { x: 50, y: 86 };
	}

	function setHistorySettings(plugin: Plugin | undefined) {
		retentionDays = plugin?.retention_days ?? 7;
		showChartOnFrame = plugin?.show_on_frame ?? false;
	}

	async function setPluginActive(plugin: Plugin, active: boolean) {
		saving = true;
		error = '';
		try {
			const action = active ? 'activate' : 'deactivate';
			const result = await request<Plugin[]>(`/api/plugins/${plugin.id}/${action}`, {
				method: 'POST'
			});
			setPlugins(result);
			if (active) {
				expandedPlugins = { ...expandedPlugins, [plugin.id]: true };
			}
			toaster.success({
				title: `${plugin.name} ${active ? 'activated' : 'deactivated'}`
			});
		} catch (reason) {
			error = errorText(reason);
		} finally {
			saving = false;
		}
	}

	function togglePluginExpanded(pluginID: string) {
		expandedPlugins = { ...expandedPlugins, [pluginID]: !expandedPlugins[pluginID] };
	}

	async function saveSettings(pluginID: string, body: Record<string, unknown>) {
		saving = true;
		error = '';
		try {
			const result = await request<Plugin[]>(`/api/plugins/${pluginID}`, {
				method: 'PUT',
				body: JSON.stringify(body)
			});
			setPlugins(result);
			toaster.success({ title: 'Plugin settings saved' });
		} catch (reason) {
			error = errorText(reason);
		} finally {
			saving = false;
		}
	}

	async function saveDesign() {
		saving = true;
		error = '';
		try {
			const result = await request<Plugin[]>('/api/plugins/design', {
				method: 'PUT',
				body: JSON.stringify({
					position: layoutPosition,
					items: layoutItems,
					styles: layoutStyles,
					quote_position: quotePosition,
					quote_style: { color: quoteColor, tone: quoteTone, shadow: quoteShadow }
				})
			});
			setPlugins(result);
			toaster.success({ title: 'Screen design saved' });
		} catch (reason) {
			error = errorText(reason);
		} finally {
			saving = false;
		}
	}

	function selectLayoutPreset(presetID: string) {
		const preset = presets[presetID];
		if (!preset) {
			layoutPosition = 'custom';
			return;
		}
		layoutPosition = preset.position;
		layoutItems = structuredClone(preset.items);
		quotePosition = { ...preset.quotePosition };
		layoutStyles = structuredClone(preset.styles);
		quoteColor = preset.quoteStyle.color;
		quoteTone = preset.quoteStyle.tone;
		quoteShadow = preset.quoteStyle.shadow;
	}

	function getElementPosition(item: LayoutItemName): ElementPosition {
		return item === 'quote' ? quotePosition : layoutItems[item];
	}

	function setElementPosition(item: LayoutItemName, position: ElementPosition) {
		layoutPosition = 'custom';
		if (item === 'quote') {
			quotePosition = position;
			return;
		}
		layoutItems = { ...layoutItems, [item]: position };
	}

	function quoteVisualStyle(): QuoteStyle {
		return { color: quoteColor, tone: quoteTone, shadow: quoteShadow };
	}

	function updateSelectedStyle(field: keyof ElementVisualStyle, value: string) {
		if (selectedDesignItem === 'quote') {
			if (field === 'color') quoteColor = value;
			if (field === 'tone') quoteTone = value;
			if (field === 'shadow') quoteShadow = value;
			return;
		}
		layoutStyles = {
			...layoutStyles,
			[selectedDesignItem]: { ...layoutStyles[selectedDesignItem], [field]: value }
		};
	}

	function toggleSource(key: string) {
		hiddenSources = hiddenSources.includes(key)
			? hiddenSources.filter((source) => source !== key)
			: [...hiddenSources, key];
	}

	function startLayoutDrag(event: PointerEvent, item: LayoutItemName) {
		if (!(event.currentTarget instanceof HTMLButtonElement)) return;
		draggingItem = item;
		selectedDesignItem = item;
		heldSnap = { x: null, y: null };
		event.currentTarget.setPointerCapture(event.pointerId);
		moveLayoutItem(event);
	}

	function moveLayoutItem(event: PointerEvent) {
		if (!draggingItem || !layoutPreview) return;
		const bounds = layoutPreview.getBoundingClientRect();
		const rawX = Math.max(0, Math.min(100, ((event.clientX - bounds.left) / bounds.width) * 100));
		const rawY = Math.max(0, Math.min(100, ((event.clientY - bounds.top) / bounds.height) * 100));
		const anchors = layoutElementLabels
			.filter(({ key }) => key !== draggingItem)
			.map(({ key }) => getElementPosition(key));
		const xSnap = magneticSnap(
			rawX,
			[10, 25, 50, 75, 90, ...anchors.map((anchor) => anchor.x)],
			heldSnap.x
		);
		const ySnap = magneticSnap(
			rawY,
			[10, 25, 50, 75, 90, ...anchors.map((anchor) => anchor.y)],
			heldSnap.y
		);
		heldSnap = { x: xSnap.target, y: ySnap.target };
		snapGuides = { x: xSnap.target, y: ySnap.target };
		if (layoutPosition !== 'custom') layoutPosition = 'custom';
		setElementPosition(draggingItem, {
			x: Math.round(xSnap.value),
			y: Math.round(ySnap.value)
		});
	}

	function stopLayoutDrag() {
		draggingItem = null;
		heldSnap = { x: null, y: null };
		snapGuides = { x: null, y: null };
	}
</script>

<svelte:head>
	<title>Plugins · Picture Frame</title>
</svelte:head>

<div class="mx-auto max-w-5xl space-y-6">
	<header
		class="from-primary-500/10 via-surface-100-900 to-surface-100-900 rounded-2xl border bg-linear-to-br p-6 sm:p-8"
	>
		<div class="text-primary-500 mb-3 flex items-center gap-2 text-sm font-semibold">
			<span class="bg-primary-500 size-2 rounded-full"></span>
			FRAME EXTENSIONS
		</div>
		<h1 class="h2">Plugins</h1>
		<p class="text-surface-500-400 mt-2 max-w-2xl text-sm leading-relaxed">
			Make your frame yours. Activate the features you want, then fine-tune how they look and work.
			Everything is built in—nothing extra is downloaded.
		</p>
	</header>

	{#if error}
		<div class="alert variant-filled-error" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="text-surface-500-400">Loading plugins…</p>
	{:else}
		<div
			class="bg-surface-100-900 grid gap-3 rounded-2xl border p-4 sm:grid-cols-[minmax(14rem,1fr)_12rem_12rem] sm:items-end sm:p-5"
		>
			<label class="flex flex-col gap-1.5 text-sm">
				<span class="font-semibold">Search plugins</span>
				<div class="relative">
					<svg
						class="text-surface-500-400 pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						aria-hidden="true"
					>
						<circle cx="11" cy="11" r="7" />
						<path d="m20 20-4-4" />
					</svg>
					<input
						class="input pl-10"
						type="search"
						bind:value={searchQuery}
						placeholder="Name, category or description"
						aria-label="Search plugins"
						data-testid="plugin-search"
					/>
				</div>
			</label>
			<label class="flex flex-col gap-1.5 text-sm">
				<span class="font-semibold">Category</span>
				<select
					class="select"
					bind:value={selectedCategory}
					aria-label="Filter plugins by category"
				>
					<option value="all">All categories</option>
					{#each categories as category (category)}
						<option value={category}>{category}</option>
					{/each}
				</select>
			</label>
			<label class="flex flex-col gap-1.5 text-sm">
				<span class="font-semibold">Status</span>
				<select class="select" bind:value={selectedStatus} aria-label="Filter plugins by status">
					<option value="all">All plugins</option>
					<option value="active">Active</option>
					<option value="inactive">Inactive</option>
				</select>
			</label>
		</div>
		<div class="flex items-center justify-between gap-3">
			<p class="text-surface-500-400 text-sm" aria-live="polite" data-testid="plugin-result-count">
				Showing {filteredPlugins.length} of {plugins.length} plugins
			</p>
			{#if searchQuery || selectedCategory !== 'all' || selectedStatus !== 'all'}
				<button
					type="button"
					class="btn variant-ghost text-sm"
					onclick={() => {
						searchQuery = '';
						selectedCategory = 'all';
						selectedStatus = 'all';
					}}
					data-testid="plugin-filter-reset"
				>
					Clear filters
				</button>
			{/if}
		</div>
		<div class="grid gap-5">
			{#each filteredPlugins as plugin (plugin.id)}
				<section class="card bg-surface-100-900 overflow-hidden rounded-2xl border">
					<div class="flex items-center justify-between gap-4 p-4 sm:p-5">
						<h2 class="h4 min-w-0 flex-1">
							<button
								type="button"
								class="flex w-full items-center justify-between gap-3 text-left"
								onclick={() => togglePluginExpanded(plugin.id)}
								aria-expanded={expandedPlugins[plugin.id] ?? false}
								aria-controls={`plugin-panel-${plugin.id}`}
								data-testid="plugin-expand-{plugin.id}"
							>
								<span class="truncate">{plugin.name}</span>
								<svg
									class="text-surface-500-400 size-4 shrink-0 transition-transform"
									class:rotate-180={expandedPlugins[plugin.id]}
									viewBox="0 0 24 24"
									fill="none"
									stroke="currentColor"
									stroke-width="2"
									aria-hidden="true"
								>
									<path d="m6 9 6 6 6-6" />
								</svg>
							</button>
						</h2>
						<Switch
							checked={plugin.enabled}
							disabled={saving || (plugin.id === 'daily-quote' && !quoteURL.trim())}
							onCheckedChange={({ checked }) => setPluginActive(plugin, checked)}
							data-testid="plugin-switch-{plugin.id}"
						>
							<Switch.HiddenInput />
							<Switch.Label class="sr-only">Enable {plugin.name}</Switch.Label>
							<Switch.Control><Switch.Thumb /></Switch.Control>
						</Switch>
					</div>

					<div
						id={`plugin-panel-${plugin.id}`}
						class="border-surface-300-700 border-t"
						hidden={!expandedPlugins[plugin.id]}
					>
						<div class="p-5 sm:p-6">
							<div class="mb-1 flex flex-wrap items-center gap-2">
								<span class="badge variant-soft-primary">{plugin.category}</span>
								<span
									class="badge {plugin.enabled ? 'variant-soft-success' : 'variant-soft'}"
									aria-live="polite"
								>
									{plugin.enabled ? 'Active' : 'Off'}
								</span>
							</div>
							<p class="text-surface-500-400 text-sm leading-relaxed">
								{plugin.description}
							</p>
						</div>

						{#if plugin.id === 'daily-quote' && !quoteURL.trim()}
							<p
								class="text-surface-500-400 border-surface-300-700 border-t px-5 py-3 text-xs sm:px-6"
							>
								Add a quote server URL below before activating this plugin.
							</p>
						{/if}

						{#if plugin.id === 'layout'}
							<form
								class="border-surface-300-700 grid gap-4 border-t p-5 sm:p-6"
								onsubmit={(event) => {
									event.preventDefault();
									void saveDesign();
								}}
							>
								<div class="w-full">
									<h3 class="font-semibold">Screen arrangement</h3>
									<p class="text-surface-500-400 mt-1 text-xs">
										Choose a preset, then drag elements over the live photo preview to fine-tune
										them.
									</p>
								</div>
								<label class="flex max-w-lg flex-col gap-1 text-sm">
									<span>Layout preset</span>
									<select
										class="select"
										value={layoutPosition}
										onchange={(event) => selectLayoutPreset(event.currentTarget.value)}
									>
										{#each Object.entries(presets) as [id, preset] (id)}
											<option value={id}>{preset.label}</option>
										{/each}
										<option value="custom">Custom · free placement</option>
									</select>
								</label>
								<div
									bind:this={layoutPreview}
									class="border-surface-300-700 relative w-full touch-none overflow-hidden rounded-xl border bg-linear-to-br from-sky-900 via-slate-700 to-amber-900"
									style={`aspect-ratio:${previewAspect}`}
									aria-label="Frame preview. Drag elements to arrange them."
									data-testid="layout-preview"
								>
									{#if currentPhotoNames.length > 1}
										<div class={`absolute inset-0 flex ${previewAspect < 1 ? 'flex-col' : ''}`}>
											{#each currentPhotoNames.slice(0, 2) as name (name)}
												<img
													class={`${previewAspect < 1 ? 'h-1/2 w-full' : 'h-full w-1/2'} object-cover`}
													src="/img/{name}"
													alt=""
												/>
											{/each}
										</div>
									{:else if currentPhotoNames.length === 1}
										<img
											class="absolute inset-0 h-full w-full object-cover"
											src="/img/{currentPhotoNames[0]}"
											alt=""
										/>
									{:else}
										<div
											class="absolute inset-0 bg-linear-to-br from-sky-950 via-slate-700 to-orange-950"
										>
											<div
												class="absolute inset-0 [background-image:radial-gradient(circle_at_75%_25%,#fef3c7_0,transparent_25%),linear-gradient(160deg,transparent_35%,#111827_36%,#334155_70%,#1e293b_71%)] opacity-30"
											></div>
										</div>
									{/if}
									<div class="absolute inset-0 bg-black/10"></div>
									{#if snapGuides.x !== null}
										<div
											class="pointer-events-none absolute inset-y-0 border-l border-dashed border-cyan-300/90"
											style={`left:${snapGuides.x}%`}
										></div>
									{/if}
									{#if snapGuides.y !== null}
										<div
											class="pointer-events-none absolute inset-x-0 border-t border-dashed border-cyan-300/90"
											style={`top:${snapGuides.y}%`}
										></div>
									{/if}
									{#each layoutElements as positionedItem (positionedItem.key)}
										{@const elementStyle =
											positionedItem.key === 'quote'
												? quoteVisualStyle()
												: layoutStyles[positionedItem.key]}
										<button
											type="button"
											class="absolute z-10 -translate-x-1/2 -translate-y-1/2 cursor-grab touch-none border border-white/35 text-left text-white shadow-lg transition-[box-shadow,outline] active:cursor-grabbing"
											class:ring-2={selectedDesignItem === positionedItem.key}
											class:ring-cyan-300={selectedDesignItem === positionedItem.key}
											style={`left:${positionedItem.item.x}%;top:${positionedItem.item.y}%;${visualStyleCss(elementStyle)}`}
											onpointerdown={(event) => startLayoutDrag(event, positionedItem.key)}
											onpointermove={moveLayoutItem}
											onpointerup={stopLayoutDrag}
											onpointercancel={stopLayoutDrag}
											data-testid="layout-item-{positionedItem.key}"
											aria-label={`Drag ${positionedItem.label} to reposition`}
										>
											{#if positionedItem.key === 'clock'}
												<div
													class="text-[clamp(.65rem,2.4vw,1.8rem)] leading-none font-semibold tabular-nums"
												>
													10:42
												</div>
												<div class="mt-1 text-[clamp(.38rem,1vw,.72rem)] tracking-widest uppercase">
													Monday · 13 December
												</div>
											{:else if positionedItem.key === 'readings'}
												<div class="flex gap-2 text-[clamp(.5rem,1.6vw,1.1rem)] font-medium">
													<span>21.5° inside</span><span>16° outside</span>
												</div>
											{:else if positionedItem.key === 'quote'}
												<div
													class="max-w-[26vw] text-center text-[clamp(.45rem,1.25vw,.9rem)] italic"
												>
													“Every day is a fresh beginning.”
												</div>
											{:else}
												<div class="text-[clamp(.38rem,1vw,.7rem)] font-semibold">
													Temperature · 24h
												</div>
												<svg
													viewBox="0 0 120 34"
													class="mt-1 h-[clamp(1rem,3vw,2.2rem)] w-[clamp(3rem,12vw,8rem)]"
												>
													<polyline
														points="2,25 20,18 37,22 55,9 73,15 91,5 118,12"
														fill="none"
														stroke={elementStyle.color}
														stroke-width="2"
														stroke-linecap="round"
														stroke-linejoin="round"
													/>
												</svg>
											{/if}
										</button>
									{/each}
									<div
										class="pointer-events-none absolute right-2 bottom-2 rounded bg-black/45 px-2 py-1 text-[clamp(.4rem,.8vw,.65rem)] text-white/80"
									>
										{currentPhotoNames.length
											? 'Live frame photo'
											: 'Preview model · no current photo'}
									</div>
								</div>
								<div
									class="grid gap-4 sm:grid-cols-[minmax(12rem,1fr)_repeat(3,minmax(8rem,1fr))] sm:items-end"
								>
									<label class="flex flex-col gap-1 text-sm">
										<span class="font-semibold">Style this element</span>
										<select class="select" bind:value={selectedDesignItem}>
											{#each layoutElementLabels as item (item.key)}
												<option value={item.key}>{item.label}</option>
											{/each}
										</select>
									</label>
									<label class="flex flex-col gap-1 text-sm">
										<span>Text color</span>
										<input
											class="input h-11 p-1"
											type="color"
											value={selectedVisualStyle.color}
											oninput={(event) => updateSelectedStyle('color', event.currentTarget.value)}
										/>
									</label>
									<label class="flex flex-col gap-1 text-sm">
										<span>Background tone</span>
										<select
											class="select"
											value={selectedVisualStyle.tone}
											onchange={(event) => updateSelectedStyle('tone', event.currentTarget.value)}
										>
											<option value="none">Transparent</option>
											<option value="dark">Dark glass</option>
											<option value="light">Light</option>
											<option value="warm">Warm</option>
											<option value="cool">Cool</option>
										</select>
									</label>
									<label class="flex flex-col gap-1 text-sm">
										<span>Text shadow</span>
										<select
											class="select"
											value={selectedVisualStyle.shadow}
											onchange={(event) => updateSelectedStyle('shadow', event.currentTarget.value)}
										>
											<option value="none">None</option>
											<option value="soft">Soft</option>
											<option value="strong">Strong</option>
										</select>
									</label>
								</div>
								<p class="text-surface-500-400 text-xs">
									Drag the selected frame elements. Alignment guides gently snap within 2% and
									release after 4.5%, so you can still pull elements freely. Saving applies
									positions and visual styles for the clock, readings, quote, and chart together.
								</p>
								<div>
									<button class="btn variant-filled-primary" disabled={saving}>
										Save screen design
									</button>
								</div>
							</form>
						{/if}

						{#if plugin.id === 'daily-quote'}
							<form
								class="border-surface-300-700 grid gap-4 border-t p-5 sm:p-6 md:grid-cols-2"
								onsubmit={(event) => {
									event.preventDefault();
									void saveSettings(plugin.id, {
										url: quoteURL,
										json_path: quoteJSONPath,
										refresh: quoteRefresh,
										font_family: quoteFontFamily,
										color: quoteColor,
										font_size: quoteFontSize,
										quote_position: quotePosition,
										tone: quoteTone,
										shadow: quoteShadow
									});
								}}
							>
								<div class="md:col-span-2">
									<h3 class="font-semibold">Daily quote</h3>
									<p class="text-surface-500-400 mt-1 text-xs">
										Connect a text or JSON endpoint and style the quote on your frame.
									</p>
								</div>
								<label class="flex flex-col gap-1 text-sm md:col-span-2">
									<span>Quote server URL</span>
									<input
										class="input"
										type="url"
										required
										bind:value={quoteURL}
										placeholder="https://example.net/api/quote"
									/>
								</label>
								<label class="flex flex-col gap-1 text-sm">
									<span>JSON text path (optional for plain text)</span>
									<input
										class="input"
										bind:value={quoteJSONPath}
										placeholder="items.0.description"
									/>
									<span class="text-surface-500-400 text-xs">
										Dotted paths support array indexes, e.g. items.0.description.
									</span>
								</label>
								<label class="flex flex-col gap-1 text-sm">
									<span>Refresh interval</span>
									<select class="select" bind:value={quoteRefresh}>
										<option value="1h">Every hour</option>
										<option value="6h">Every 6 hours</option>
										<option value="12h">Every 12 hours</option>
										<option value="24h">Every 24 hours</option>
									</select>
								</label>
								<label class="flex flex-col gap-1 text-sm">
									<span>Typeface</span>
									<select class="select" bind:value={quoteFontFamily}>
										<option value="sans">Frame sans</option>
										<option value="google-sans">Google Sans</option>
										<option value="schibsted">Schibsted Grotesk</option>
										<option value="rounded">Rounded</option>
										<option value="condensed">Condensed</option>
										<option value="serif">Georgia · Serif</option>
										<option value="classic">Palatino · Classic serif</option>
										<option value="monospace">Monospace</option>
									</select>
								</label>
								<label class="flex flex-col gap-1 text-sm">
									<span>Text color</span>
									<input class="input h-11 p-1" type="color" bind:value={quoteColor} />
								</label>
								<label class="flex flex-col gap-1 text-sm">
									<span>Text size ({quoteFontSize} rem)</span>
									<input
										class="w-full"
										type="range"
										min="0.75"
										max="4"
										step="0.25"
										bind:value={quoteFontSize}
									/>
								</label>
								<p class="text-surface-500-400 text-xs">
									To change the quote position, drag it in the screen design preview above.
								</p>
								<div class="md:col-span-2">
									<button class="btn variant-filled-primary" disabled={saving}>
										Save quote settings
									</button>
								</div>
							</form>
						{/if}

						{#if plugin.id === 'temperature-history'}
							<div class="border-surface-300-700 space-y-4 border-t p-5 sm:p-6">
								<div>
									<h3 class="font-semibold">Temperature and humidity history</h3>
									<p class="text-surface-500-400 mt-1 text-xs">
										Explore both readings over time and compare a sensor with the internet.
									</p>
								</div>
								<form
									class="flex flex-wrap items-end gap-3"
									onsubmit={(event) => {
										event.preventDefault();
										void saveSettings(plugin.id, {
											retention_days: retentionDays,
											show_on_frame: showChartOnFrame
										});
									}}
								>
									<label class="flex flex-col gap-1 text-sm">
										<span>Keep readings for</span>
										<select class="select" bind:value={retentionDays}>
											{#each [1, 3, 7, 14, 30] as days (days)}
												<option value={days}>{days} days</option>
											{/each}
										</select>
									</label>
									<label class="flex items-center gap-2 text-sm">
										<input type="checkbox" bind:checked={showChartOnFrame} />
										<span>Show a 24-hour temperature chart on the frame</span>
									</label>
									<button class="btn variant-filled-primary" disabled={saving}>
										Save settings
									</button>
								</form>

								{#if plugin.enabled}
									<div class="grid gap-3 sm:grid-cols-3">
										<label class="flex flex-col gap-1 text-sm">
											<span>History range</span>
											<select class="select" bind:value={selectedHours}>
												<option value="1">Last hour</option>
												<option value="3">Last 3 hours</option>
												<option value="6">Last 6 hours</option>
												<option value="12">Last 12 hours</option>
												<option value="24">Last 24 hours</option>
												<option value="72">Last 3 days</option>
												<option value="168">Last 7 days</option>
												<option value="720">Last 30 days</option>
											</select>
										</label>
										<label class="flex flex-col gap-1 text-sm">
											<span>Chart layout</span>
											<select class="select" bind:value={historyChartMode}>
												<option value="combined">Combined chart</option>
												<option value="separate">Separate charts</option>
											</select>
										</label>
										<label class="flex flex-col gap-1 text-sm">
											<span>Compare sensor with internet</span>
											<select class="select" bind:value={compareSensor}>
												<option value="">Show all sensor series</option>
												{#each comparisonOptions as option (option.key)}
													<option value={option.key}>{option.label}</option>
												{/each}
											</select>
										</label>
									</div>

									{#if historyLoading && samples.length === 0}
										<p class="text-surface-500-400">Loading history…</p>
									{:else if lines.length === 0 && chartSources.length > 0}
										<p class="text-surface-500-400">
											Select at least one source to show it in the chart.
										</p>
									{:else if lines.length === 0}
										<p class="text-surface-500-400">
											No temperature or humidity readings in this range yet. New sensor and internet
											readings will appear here automatically.
										</p>
									{:else}
										{#if historyChartMode === 'combined'}
											<HistoryPlot
												{lines}
												mode="combined"
												{temperatureRange}
												{humidityRange}
												hours={Number(selectedHours)}
											/>
										{:else}
											<div class="grid gap-4 lg:grid-cols-2">
												<section class="bg-surface-50-950 rounded-xl border p-4">
													<h4 class="mb-2 font-semibold">Temperature</h4>
													{#if temperatureLines.length > 0}
														<HistoryPlot
															lines={temperatureLines}
															mode="temperature"
															{temperatureRange}
															{humidityRange}
															hours={Number(selectedHours)}
														/>
													{:else}
														<p class="text-surface-500-400 text-sm">
															No temperature samples for this period.
														</p>
													{/if}
												</section>
												<section class="bg-surface-50-950 rounded-xl border p-4">
													<h4 class="mb-2 font-semibold">Humidity</h4>
													{#if humidityLines.length > 0}
														<HistoryPlot
															lines={humidityLines}
															mode="humidity"
															{temperatureRange}
															{humidityRange}
															hours={Number(selectedHours)}
														/>
													{:else}
														<p class="text-surface-500-400 text-sm">
															No humidity samples for this period.
														</p>
													{/if}
												</section>
											</div>
										{/if}
									{/if}
									{#if chartSources.length > 0}
										<div class="flex flex-wrap gap-x-4 gap-y-2 text-sm">
											{#each chartSources as source (source.key)}
												<label class="flex items-center gap-2">
													<input
														type="checkbox"
														checked={!hiddenSources.includes(source.key)}
														onchange={() => toggleSource(source.key)}
													/>
													<span
														class="size-2.5 rounded-full"
														style={`background-color:${colorBySeries[source.key]}`}
													></span>
													{source.label}
												</label>
											{/each}
										</div>
									{/if}
								{/if}
							</div>
						{/if}
					</div>
				</section>
			{:else}
				<div class="bg-surface-100-900 rounded-2xl border px-6 py-12 text-center">
					<p class="font-semibold">No plugins match those filters</p>
					<p class="text-surface-500-400 mt-1 text-sm">
						Try another search term or clear your filters.
					</p>
				</div>
			{/each}
		</div>
	{/if}
</div>

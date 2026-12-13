<script lang="ts">
	import { onMount } from 'svelte';
	import { toaster } from '#lib/toaster.js';

	type Plugin = {
		id: string;
		name: string;
		category: string;
		description: string;
		installed: boolean;
		enabled: boolean;
		position?: string;
		items?: LayoutItems;
		url?: string;
		json_path?: string;
		refresh?: string;
		font_family?: string;
		color?: string;
		font_size?: number;
		quote_position?: ElementPosition;
		retention_days?: number;
		show_on_frame?: boolean;
	};

	type Sample = {
		timestamp: string;
		source: string;
		label: string;
		value: number;
	};

	type Line = {
		key: string;
		label: string;
		color: string;
		points: string;
	};

	type ElementPosition = { x: number; y: number };
	type LayoutItems = {
		clock: ElementPosition;
		readings: ElementPosition;
		chart: ElementPosition;
	};
	type LayoutItemName = keyof LayoutItems;

	const colors = ['#7dd3fc', '#fbbf24', '#a78bfa', '#f87171', '#4ade80', '#fb7185'];
	const chart = { width: 720, height: 240, inset: 24 };
	const defaultLayoutItems: LayoutItems = {
		clock: { x: 15, y: 75 },
		readings: { x: 78, y: 75 },
		chart: { x: 85, y: 15 }
	};
	const freshLayoutItems = (): LayoutItems => ({
		clock: { ...defaultLayoutItems.clock },
		readings: { ...defaultLayoutItems.readings },
		chart: { ...defaultLayoutItems.chart }
	});
	const layoutElementLabels: { key: LayoutItemName; label: string }[] = [
		{ key: 'clock', label: 'Clock and date' },
		{ key: 'readings', label: 'Sensor readings' },
		{ key: 'chart', label: 'Temperature chart' }
	];
	let plugins = $state<Plugin[]>([]);
	let samples = $state<Sample[]>([]);
	let hiddenSources = $state<string[]>([]);
	let selectedHours = $state('24');
	let quoteURL = $state('');
	let quoteJSONPath = $state('');
	let quoteRefresh = $state('6h');
	let quoteFontFamily = $state('sans');
	let quoteColor = $state('#fff8f0');
	let quoteFontSize = $state(1.25);
	let quotePosition = $state<ElementPosition>({ x: 50, y: 86 });
	let layoutPosition = $state('bottom');
	let layoutItems = $state<LayoutItems>(freshLayoutItems());
	let layoutPreview = $state<HTMLDivElement>();
	let draggingItem: LayoutItemName | null = null;
	let layoutElements = $derived(
		layoutElementLabels.map(({ key, label }) => ({ key, label, item: layoutItems[key] }))
	);
	let retentionDays = $state(7);
	let showChartOnFrame = $state(false);
	let loading = $state(true);
	let saving = $state(false);
	let historyLoading = $state(false);
	let error = $state('');

	const history = $derived(plugins.find((plugin) => plugin.id === 'temperature-history'));
	const sourceOptions = $derived.by(() => {
		const options: Record<string, string> = {};
		for (const sample of samples) {
			const key = `${sample.source}:${sample.label}`;
			const source = sample.source === 'internet' ? '' : ` · ${sample.source}`;
			options[key] = `${sample.label}${source}`;
		}
		return Object.entries(options).map(([key, label]) => ({ key, label }));
	});
	const lines = $derived.by(() => {
		const colorBySource: Record<string, string> = {};
		for (const [index, source] of sourceOptions.entries()) {
			colorBySource[source.key] = colors[index % colors.length];
		}
		return buildLines(samples, Number(selectedHours), hiddenSources, colorBySource);
	});
	const valueRange = $derived.by(() => {
		if (samples.length === 0) return null;
		let min = samples[0].value;
		let max = samples[0].value;
		for (const sample of samples) {
			min = Math.min(min, sample.value);
			max = Math.max(max, sample.value);
		}
		if (min === max) {
			min -= 1;
			max += 1;
		}
		return { min, max };
	});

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
					`/api/plugins/temperature-history/history?hours=${hours}`
				);
				if (active) {
					samples = result;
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
	}

	function setQuoteSettings(plugin: Plugin | undefined) {
		quoteURL = plugin?.url ?? '';
		quoteJSONPath = plugin?.json_path ?? '';
		quoteRefresh = plugin?.refresh ?? '6h';
		quoteFontFamily = plugin?.font_family ?? 'sans';
		quoteColor = plugin?.color ?? '#fff8f0';
		quoteFontSize = plugin?.font_size ?? 1.25;
		quotePosition = plugin?.quote_position ?? { x: 50, y: 86 };
	}

	function setHistorySettings(plugin: Plugin | undefined) {
		retentionDays = plugin?.retention_days ?? 7;
		showChartOnFrame = plugin?.show_on_frame ?? false;
	}

	async function lifecycle(plugin: Plugin, action: 'install' | 'uninstall' | 'enable' | 'disable') {
		saving = true;
		error = '';
		try {
			const result = await request<Plugin[]>(`/api/plugins/${plugin.id}/${action}`, {
				method: 'POST'
			});
			setPlugins(result);
			toaster.success({
				title: `${plugin.name} ${action === 'install' ? 'installed' : action === 'uninstall' ? 'removed' : action + 'd'}`
			});
		} catch (reason) {
			error = errorText(reason);
		} finally {
			saving = false;
		}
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

	function toggleSource(key: string) {
		hiddenSources = hiddenSources.includes(key)
			? hiddenSources.filter((source) => source !== key)
			: [...hiddenSources, key];
	}

	function startLayoutDrag(event: PointerEvent, item: LayoutItemName) {
		if (!(event.currentTarget instanceof HTMLButtonElement)) return;
		draggingItem = item;
		event.currentTarget.setPointerCapture(event.pointerId);
		moveLayoutItem(event);
	}

	function moveLayoutItem(event: PointerEvent) {
		if (!draggingItem || !layoutPreview) return;
		const bounds = layoutPreview.getBoundingClientRect();
		const x = Math.round(
			Math.max(0, Math.min(100, ((event.clientX - bounds.left) / bounds.width) * 100))
		);
		const y = Math.round(
			Math.max(0, Math.min(100, ((event.clientY - bounds.top) / bounds.height) * 100))
		);
		layoutItems = { ...layoutItems, [draggingItem]: { x, y } };
	}

	function stopLayoutDrag() {
		draggingItem = null;
	}

	function buildLines(
		data: Sample[],
		hours: number,
		hidden: string[],
		colorBySource: Record<string, string>
	): Line[] {
		const grouped: Record<string, Sample[]> = {};
		for (const sample of data) {
			const key = `${sample.source}:${sample.label}`;
			if (hidden.includes(key)) continue;
			const group = grouped[key] ?? [];
			group.push(sample);
			grouped[key] = group;
		}
		const values = data.map((sample) => sample.value);
		if (values.length === 0) return [];
		let min = values[0];
		let max = values[0];
		for (const value of values) {
			min = Math.min(min, value);
			max = Math.max(max, value);
		}
		if (max === min) {
			min -= 1;
			max += 1;
		}
		const now = Date.now();
		const start = now - hours * 60 * 60 * 1000;
		const plotWidth = chart.width - chart.inset * 2;
		const plotHeight = chart.height - chart.inset * 2;
		return Object.entries(grouped).map(([key, points], index) => {
			const step = Math.max(1, Math.ceil(points.length / 300));
			const selected = points.filter((_, pointIndex) => pointIndex % step === 0);
			if (selected[selected.length - 1] !== points[points.length - 1]) {
				selected.push(points[points.length - 1]);
			}
			const coordinates = selected.map((point) => {
				const x =
					chart.inset + ((Date.parse(point.timestamp) - start) / (hours * 3_600_000)) * plotWidth;
				const y = chart.height - chart.inset - ((point.value - min) / (max - min)) * plotHeight;
				return `${Math.max(chart.inset, Math.min(chart.width - chart.inset, x)).toFixed(1)},${y.toFixed(1)}`;
			});
			const source = points[0].source === 'internet' ? '' : ` · ${points[0].source}`;
			return {
				key,
				label: `${points[0].label}${source}`,
				color: colorBySource[key] ?? colors[index % colors.length],
				points: coordinates.join(' ')
			};
		});
	}
</script>

<svelte:head>
	<title>Plugins · Picture Frame</title>
</svelte:head>

<div class="mx-auto max-w-4xl space-y-6">
	<header class="space-y-1">
		<h1 class="h2">Plugins</h1>
		<p class="text-surface-500-400 text-sm">
			Manage the bundled extensions for your frame. Plugins are included with the firmware; no
			external code is downloaded or run.
		</p>
	</header>

	{#if error}
		<div class="alert variant-filled-error" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="text-surface-500-400">Loading plugins…</p>
	{:else}
		<div class="space-y-4">
			{#each plugins as plugin (plugin.id)}
				<section class="card bg-surface-100-900 space-y-4 p-5">
					<div class="flex flex-wrap items-start justify-between gap-4">
						<div class="min-w-0 flex-1">
							<div class="mb-1 flex flex-wrap items-center gap-2">
								<h2 class="h4">{plugin.name}</h2>
								<span class="badge variant-soft-primary">{plugin.category}</span>
								{#if plugin.installed}
									<span
										class="badge {plugin.enabled ? 'variant-soft-success' : 'variant-soft-warning'}"
									>
										{plugin.enabled ? 'Active' : 'Inactive'}
									</span>
								{/if}
							</div>
							<p class="text-surface-500-400 text-sm">{plugin.description}</p>
						</div>
						<div class="flex flex-wrap gap-2">
							{#if !plugin.installed}
								<button
									class="btn variant-filled-primary"
									disabled={saving}
									onclick={() => lifecycle(plugin, 'install')}
								>
									Install
								</button>
							{:else}
								<button
									class="btn variant-filled-primary"
									disabled={saving}
									onclick={() => lifecycle(plugin, plugin.enabled ? 'disable' : 'enable')}
								>
									{plugin.enabled ? 'Deactivate' : 'Activate'}
								</button>
								<button
									class="btn variant-soft"
									disabled={saving}
									onclick={() => lifecycle(plugin, 'uninstall')}
								>
									Uninstall
								</button>
							{/if}
						</div>
					</div>

					{#if plugin.installed && plugin.id === 'layout'}
						<form
							class="border-surface-300-700 flex flex-wrap items-end gap-3 border-t pt-4"
							onsubmit={(event) => {
								event.preventDefault();
								void saveSettings(plugin.id, { position: layoutPosition, items: layoutItems });
							}}
						>
							<label class="flex min-w-48 flex-1 flex-col gap-1 text-sm">
								<span>Overlay arrangement</span>
								<select class="select" bind:value={layoutPosition}>
									<option value="bottom">Preset: clock and readings at the bottom</option>
									<option value="top">Preset: clock and readings at the top</option>
									<option value="left">Preset: vertical column on the left</option>
									<option value="custom">Custom: position each item</option>
								</select>
							</label>
							<button class="btn variant-filled-primary" disabled={saving}>Save layout</button>
							{#if layoutPosition === 'custom'}
								<div class="grid w-full gap-4 border-t pt-4 sm:grid-cols-3">
									<div
										bind:this={layoutPreview}
										class="border-surface-300-700 from-surface-200-800 to-surface-100-900 relative aspect-video w-full touch-none overflow-hidden rounded-lg border bg-linear-to-br sm:col-span-3"
										aria-label="Drag screen items to position them"
									>
										{#each layoutElements as positionedItem (positionedItem.key)}
											<button
												type="button"
												class="border-primary-500 bg-surface-900/90 absolute -translate-x-1/2 -translate-y-1/2 cursor-grab touch-none rounded-md border px-3 py-2 text-xs font-semibold shadow active:cursor-grabbing"
												style={`left:${positionedItem.item.x}%;top:${positionedItem.item.y}%`}
												onpointerdown={(event) => startLayoutDrag(event, positionedItem.key)}
												onpointermove={moveLayoutItem}
												onpointerup={stopLayoutDrag}
												onpointercancel={stopLayoutDrag}
											>
												{positionedItem.label}
											</button>
										{/each}
									</div>
									{#each layoutElements as positionedItem (positionedItem.key)}
										<fieldset class="space-y-2">
											<legend class="text-sm font-semibold">{positionedItem.label}</legend>
											<label class="flex items-center gap-2 text-xs">
												<span class="w-5">X</span>
												<input
													class="w-full"
													type="range"
													min="0"
													max="100"
													bind:value={positionedItem.item.x}
												/>
												<output class="w-10 text-right">{positionedItem.item.x}%</output>
											</label>
											<label class="flex items-center gap-2 text-xs">
												<span class="w-5">Y</span>
												<input
													class="w-full"
													type="range"
													min="0"
													max="100"
													bind:value={positionedItem.item.y}
												/>
												<output class="w-10 text-right">{positionedItem.item.y}%</output>
											</label>
										</fieldset>
									{/each}
									<p class="text-surface-500-400 text-xs sm:col-span-3">
										Coordinates are percentages from the top-left corner of the frame. The quote
										position is configured separately below.
									</p>
								</div>
							{/if}
						</form>
					{/if}

					{#if plugin.installed && plugin.id === 'daily-quote'}
						<form
							class="border-surface-300-700 grid gap-3 border-t pt-4 md:grid-cols-2"
							onsubmit={(event) => {
								event.preventDefault();
								void saveSettings(plugin.id, {
									url: quoteURL,
									json_path: quoteJSONPath,
									refresh: quoteRefresh,
									font_family: quoteFontFamily,
									color: quoteColor,
									font_size: quoteFontSize,
									quote_position: quotePosition
								});
							}}
						>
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
								<input class="input" bind:value={quoteJSONPath} placeholder="items.0.description" />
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
									<option value="sans">Sans serif</option>
									<option value="serif">Serif</option>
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
							<fieldset class="space-y-2">
								<legend class="text-sm font-semibold">Screen position</legend>
								<label class="flex items-center gap-2 text-xs">
									<span class="w-5">X</span>
									<input
										class="w-full"
										type="range"
										min="0"
										max="100"
										bind:value={quotePosition.x}
									/>
									<output class="w-10 text-right">{quotePosition.x}%</output>
								</label>
								<label class="flex items-center gap-2 text-xs">
									<span class="w-5">Y</span>
									<input
										class="w-full"
										type="range"
										min="0"
										max="100"
										bind:value={quotePosition.y}
									/>
									<output class="w-10 text-right">{quotePosition.y}%</output>
								</label>
							</fieldset>
							<div class="md:col-span-2">
								<button class="btn variant-filled-primary" disabled={saving}>
									Save quote settings
								</button>
							</div>
						</form>
					{/if}

					{#if plugin.installed && plugin.id === 'temperature-history'}
						<div class="border-surface-300-700 space-y-4 border-t pt-4">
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
								<button class="btn variant-filled-primary" disabled={saving}>Save settings</button>
								{#if plugin.enabled}
									<label class="ml-auto flex flex-col gap-1 text-sm">
										<span>Chart range</span>
										<select class="select" bind:value={selectedHours}>
											<option value="24">Last 24 hours</option>
											<option value="72">Last 3 days</option>
											<option value="168">Last 7 days</option>
											<option value="720">Last 30 days</option>
										</select>
									</label>
								{/if}
							</form>

							{#if plugin.enabled}
								{#if historyLoading && samples.length === 0}
									<p class="text-surface-500-400">Loading temperature history…</p>
								{:else if lines.length === 0 && sourceOptions.length > 0}
									<p class="text-surface-500-400">
										Select at least one source to show it in the chart.
									</p>
								{:else if lines.length === 0}
									<p class="text-surface-500-400">
										No temperature readings in this range yet. New weather and sensor readings will
										appear here automatically.
									</p>
								{:else}
									<div class="overflow-x-auto">
										<svg
											viewBox={`0 0 ${chart.width} ${chart.height}`}
											class="w-full min-w-[34rem]"
											role="img"
											aria-label="Historical temperature chart"
										>
											{#each [0, 1, 2, 3, 4] as row (row)}
												<line
													x1={chart.inset}
													x2={chart.width - chart.inset}
													y1={chart.inset + row * ((chart.height - chart.inset * 2) / 4)}
													y2={chart.inset + row * ((chart.height - chart.inset * 2) / 4)}
													stroke="currentColor"
													stroke-opacity="0.15"
												/>
												{#if valueRange}
													<text
														x="0"
														y={chart.inset + row * ((chart.height - chart.inset * 2) / 4) + 4}
														fill="currentColor"
														font-size="13"
													>
														{(
															valueRange.max -
															row * ((valueRange.max - valueRange.min) / 4)
														).toFixed(1)}°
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
										Temperature in °C · range: {selectedHours} hours
									</p>
								{/if}
								{#if sourceOptions.length > 0}
									<div class="flex flex-wrap gap-x-4 gap-y-2 text-sm">
										{#each sourceOptions as source, index (source.key)}
											<label class="flex items-center gap-2">
												<input
													type="checkbox"
													checked={!hiddenSources.includes(source.key)}
													onchange={() => toggleSource(source.key)}
												/>
												<span
													class="size-2.5 rounded-full"
													style={`background-color:${colors[index % colors.length]}`}
												></span>
												{source.label}
											</label>
										{/each}
									</div>
								{/if}
							{/if}
						</div>
					{/if}
				</section>
			{/each}
		</div>
	{/if}
</div>

export type HistoryKind = 'temperature' | 'humidity';

export type HistorySample = {
	timestamp: string;
	kind?: HistoryKind;
	source: string;
	label: string;
	value: number;
};

export type HistoryLine = {
	key: string;
	kind: HistoryKind;
	label: string;
	color: string;
	points: string;
};

export type HistoryValueRange = { min: number; max: number } | null;

const chart = { width: 720, height: 240, inset: 36 };

export function historySampleKind(sample: HistorySample): HistoryKind {
	return sample.kind ?? 'temperature';
}

export function historySeriesKey(kind: HistoryKind, source: string, label: string): string {
	return JSON.stringify([kind, source, label]);
}

export function samplesForSensorComparison(
	samples: readonly HistorySample[],
	sensorKey: string
): HistorySample[] {
	if (!sensorKey) return [...samples];
	return samples.filter(
		(sample) =>
			historySampleKind(sample) !== 'temperature' ||
			sample.source === 'internet' ||
			historySeriesKey(historySampleKind(sample), sample.source, sample.label) === sensorKey
	);
}

export function historyValueRange(
	samples: readonly HistorySample[],
	kind: HistoryKind,
	hidden: readonly string[] = []
): HistoryValueRange {
	let min = Infinity;
	let max = -Infinity;
	for (const sample of samples) {
		if (
			historySampleKind(sample) === kind &&
			!hidden.includes(historySeriesKey(kind, sample.source, sample.label))
		) {
			min = Math.min(min, sample.value);
			max = Math.max(max, sample.value);
		}
	}
	if (min === Infinity) return null;
	if (min === max) {
		min -= 1;
		max += 1;
	}
	return { min, max };
}

export function buildHistoryLines(
	samples: readonly HistorySample[],
	hours: number,
	hidden: readonly string[],
	colorBySeries: Readonly<Record<string, string>>
): HistoryLine[] {
	const groups = new Map<string, { kind: HistoryKind; samples: HistorySample[] }>();
	for (const sample of samples) {
		const kind = historySampleKind(sample);
		const key = historySeriesKey(kind, sample.source, sample.label);
		if (hidden.includes(key)) continue;
		const group = groups.get(key) ?? { kind, samples: [] };
		group.samples.push(sample);
		groups.set(key, group);
	}

	const visible = [...groups.values()].flatMap((group) => group.samples);
	const ranges = {
		temperature: historyValueRange(visible, 'temperature'),
		humidity: historyValueRange(visible, 'humidity')
	};
	const plotWidth = chart.width - chart.inset * 2;
	const plotHeight = chart.height - chart.inset * 2;
	const start = Date.now() - hours * 3_600_000;

	return [...groups.entries()].map(([key, group]) => {
		const range = ranges[group.kind] ?? { min: 0, max: 1 };
		const points = group.samples;
		const step = Math.max(1, Math.ceil(points.length / 300));
		const selected = points.filter((_, index) => index % step === 0);
		if (selected[selected.length - 1] !== points[points.length - 1]) {
			selected.push(points[points.length - 1]);
		}
		const coordinates = selected.map((point) => {
			const x =
				chart.inset + ((Date.parse(point.timestamp) - start) / (hours * 3_600_000)) * plotWidth;
			const y =
				chart.height -
				chart.inset -
				((point.value - range.min) / (range.max - range.min)) * plotHeight;
			return `${Math.max(chart.inset, Math.min(chart.width - chart.inset, x)).toFixed(1)},${y.toFixed(1)}`;
		});
		const sample = points[0];
		const source = sample.source === 'internet' ? '' : ` · ${sample.source}`;
		return {
			key,
			kind: group.kind,
			label: `${sample.label}${source}`,
			color: colorBySeries[key] ?? '#38bdf8',
			points: coordinates.join(' ')
		};
	});
}

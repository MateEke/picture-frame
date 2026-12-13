import { describe, expect, it } from 'vitest';
import {
	buildHistoryLines,
	historySampleKind,
	historySeriesKey,
	historyValueRange,
	samplesForSensorComparison,
	type HistorySample
} from './historyChart.js';

const now = new Date();
const samples: HistorySample[] = [
	{
		timestamp: now.toISOString(),
		kind: 'temperature',
		source: 'ble',
		label: 'Bedroom',
		value: 20
	},
	{
		timestamp: now.toISOString(),
		kind: 'temperature',
		source: 'internet',
		label: 'Internet',
		value: 16
	},
	{
		timestamp: now.toISOString(),
		kind: 'temperature',
		source: 'mqtt',
		label: 'Living room',
		value: 22
	},
	{
		timestamp: now.toISOString(),
		kind: 'humidity',
		source: 'ble',
		label: 'Bedroom',
		value: 48
	}
];

describe('history chart data', () => {
	it('treats old samples without a kind as temperature', () => {
		expect(
			historySampleKind({
				timestamp: now.toISOString(),
				source: 'ble',
				label: 'Bedroom',
				value: 20
			})
		).toBe('temperature');
	});

	it('uses separate series for temperature and humidity from one sensor', () => {
		const lines = buildHistoryLines(samples, 24, [], {});
		expect(lines).toHaveLength(4);
		expect(lines.map((line) => line.kind)).toContain('temperature');
		expect(lines.map((line) => line.kind)).toContain('humidity');
	});

	it('normalizes selected sensor and internet series to the same period', () => {
		const selected = historySeriesKey('temperature', 'ble', 'Bedroom');
		const compared = samplesForSensorComparison(samples, selected);
		expect(compared.map((sample) => `${sample.kind}:${sample.source}:${sample.label}`)).toEqual([
			'temperature:ble:Bedroom',
			'temperature:internet:Internet',
			'humidity:ble:Bedroom'
		]);
	});

	it('calculates independent value ranges and respects hidden series', () => {
		expect(historyValueRange(samples, 'temperature')).toEqual({ min: 16, max: 22 });
		expect(historyValueRange(samples, 'humidity')).toEqual({ min: 47, max: 49 });
		expect(
			historyValueRange(samples, 'temperature', [
				historySeriesKey('temperature', 'ble', 'Bedroom'),
				historySeriesKey('temperature', 'mqtt', 'Living room')
			])
		).toEqual({ min: 15, max: 17 });
	});
});

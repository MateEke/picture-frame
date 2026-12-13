import { describe, expect, it } from 'vitest';
import { magneticSnap, visualStyleCss } from './layoutDesigner';

describe('layout designer helpers', () => {
	it('snaps to a nearby guide and remains there until the wider release distance', () => {
		const snapped = magneticSnap(51, [50, 75], null);
		expect(snapped).toEqual({ value: 50, target: 50 });
		expect(magneticSnap(54, [50, 75], snapped.target)).toEqual({ value: 50, target: 50 });
		expect(magneticSnap(55, [50, 75], snapped.target)).toEqual({ value: 55, target: null });
	});

	it('does not pull an element from outside the acquisition distance', () => {
		expect(magneticSnap(53, [50, 75], null)).toEqual({ value: 53, target: null });
	});

	it('maps selected visual treatments to inline CSS', () => {
		expect(visualStyleCss({ color: '#ffffff', tone: 'warm', shadow: 'strong' })).toContain(
			'background-color:rgba(68, 43, 26, 0.55)'
		);
		expect(visualStyleCss({ color: '#ffffff', tone: 'none', shadow: 'none' })).toContain(
			'text-shadow:none'
		);
	});
});

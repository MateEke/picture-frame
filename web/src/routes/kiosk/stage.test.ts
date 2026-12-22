import { describe, expect, it } from 'vitest';
import { kioskStage } from './stage';

const edges = (top: number, right: number, bottom: number, left: number) => ({
	top,
	right,
	bottom,
	left
});

describe('kioskStage', () => {
	it.each([
		{ name: 'no margins', win: [1366, 768], m: edges(0, 0, 0, 0) },
		{
			name: 'landscape opening',
			win: [1920, 1080],
			m: edges(51, 308, 51, 307)
		},
		{ name: 'portrait opening', win: [1920, 1080], m: edges(40, 560, 40, 560) },
		{ name: 'narrowest usable', win: [1920, 1080], m: edges(0, 910, 0, 910) },
		{ name: 'lowest usable', win: [1920, 1080], m: edges(490, 0, 490, 0) }
	])('fits the opening: $name', ({ win, m }) => {
		const stage = kioskStage(win[0], win[1], m);
		expect(stage.inset).toBe(`${m.top}px ${m.right}px ${m.bottom}px ${m.left}px`);
	});

	it.each([
		{ name: 'too narrow', win: [1920, 1080], m: edges(0, 911, 0, 910) },
		{ name: 'too low', win: [1920, 1080], m: edges(491, 0, 490, 0) },
		{ name: 'too narrow once rotated', win: [1080, 1920], m: edges(0, 500, 0, 500) },
		{ name: 'margins unknown', win: [1920, 1080], m: undefined }
	])('uses the full window: $name', ({ win, m }) => {
		const stage = kioskStage(win[0], win[1], m);
		expect(stage.inset).toBe('0px 0px 0px 0px');
	});

	it('takes orientation from the opening, not the window', () => {
		expect(kioskStage(1920, 1080).portrait).toBe(false);
		expect(kioskStage(1920, 1080, edges(40, 560, 40, 560)).portrait).toBe(true);
		expect(kioskStage(1000, 1000).portrait).toBe(true);
	});

	it.each([
		{ name: '1366x768', win: [1366, 768], px: 16 },
		{ name: 'its portrait twin', win: [768, 1366], px: 16 },
		{ name: 'bound by height', win: [3000, 960], px: 20 },
		{ name: 'bound by width', win: [1707.5, 1200], px: 20 }
	])('scales the root font size: $name', ({ win, px }) => {
		expect(kioskStage(win[0], win[1]).rootPx).toBe(px);
	});

	it('scales the root font size with the opening, not the window', () => {
		expect(kioskStage(1566, 868, edges(40, 150, 60, 50)).rootPx).toBe(16);
		expect(kioskStage(1920, 1080, edges(0, 576, 0, 576)).rootPx).toBe(16);
	});
});

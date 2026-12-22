import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { Heartbeat } from './heartbeat';

const mockHeartbeat = vi.fn();

vi.mock('#lib/api/sdk.gen.js', () => ({
	apiHeartbeat: (...args: unknown[]) => mockHeartbeat(...args)
}));

describe('Heartbeat', () => {
	beforeEach(() => {
		mockHeartbeat.mockResolvedValue({ error: undefined });
		vi.useFakeTimers();
	});

	afterEach(() => {
		vi.useRealTimers();
		vi.clearAllMocks();
	});

	it('does nothing until start() is called', () => {
		new Heartbeat();
		vi.advanceTimersByTime(60_000);
		expect(mockHeartbeat).not.toHaveBeenCalled();
	});

	it('sends a heartbeat immediately on start(), stamped with the build version', () => {
		const hb = new Heartbeat();
		hb.start();
		expect(mockHeartbeat).toHaveBeenCalledTimes(1);
		expect(mockHeartbeat).toHaveBeenCalledWith(
			expect.objectContaining({ query: expect.objectContaining({ version: expect.any(String) }) })
		);
		hb.stop();
	});

	describe('window size', () => {
		let win: { innerWidth: number; innerHeight: number };
		let listeners: Map<string, () => void>;

		beforeEach(() => {
			listeners = new Map();
			win = Object.assign(
				{ innerWidth: 1600, innerHeight: 900 },
				{
					addEventListener: (type: string, fn: () => void) => listeners.set(type, fn),
					removeEventListener: (type: string) => listeners.delete(type)
				}
			);
			vi.stubGlobal('window', win);
		});

		afterEach(() => vi.unstubAllGlobals());

		const size = (width: number, height: number) =>
			expect.objectContaining({ query: expect.objectContaining({ width, height }) });

		it('is on the first beat', () => {
			const hb = new Heartbeat();
			hb.start();
			expect(mockHeartbeat).toHaveBeenLastCalledWith(size(1600, 900));
			hb.stop();
		});

		it('is reported once a resize settles', () => {
			const hb = new Heartbeat();
			hb.start();
			listeners.get('resize')?.();
			vi.advanceTimersByTime(300);
			win.innerWidth = 900;
			win.innerHeight = 1600;
			listeners.get('resize')?.();

			vi.advanceTimersByTime(499);
			expect(mockHeartbeat).toHaveBeenCalledTimes(1);
			vi.advanceTimersByTime(1);
			expect(mockHeartbeat).toHaveBeenCalledTimes(2);
			expect(mockHeartbeat).toHaveBeenLastCalledWith(size(900, 1600));
			hb.stop();
		});

		it('is not reported after stop()', () => {
			const hb = new Heartbeat();
			hb.start();
			listeners.get('resize')?.();
			hb.stop();
			vi.advanceTimersByTime(1000);
			expect(mockHeartbeat).toHaveBeenCalledTimes(1);
			expect(listeners.size).toBe(0);
		});
	});

	it('continues on network errors', async () => {
		mockHeartbeat.mockRejectedValueOnce(new Error('network down'));
		const hb = new Heartbeat();
		hb.start();

		await vi.advanceTimersByTimeAsync(40_000);
		expect(mockHeartbeat).toHaveBeenCalledTimes(3);

		hb.stop();
	});

	it('sends heartbeats every defined interval', () => {
		const hb = new Heartbeat(20_000);
		hb.start();
		expect(mockHeartbeat).toHaveBeenCalledTimes(1);

		vi.advanceTimersByTime(20_000);
		expect(mockHeartbeat).toHaveBeenCalledTimes(2);

		vi.advanceTimersByTime(20_000);
		expect(mockHeartbeat).toHaveBeenCalledTimes(3);

		hb.stop();
	});

	it('stops heartbeats when stopped', () => {
		const hb = new Heartbeat(20_000);
		hb.start();
		expect(mockHeartbeat).toHaveBeenCalledTimes(1);

		hb.stop();
		vi.advanceTimersByTime(60_000);
		expect(mockHeartbeat).toHaveBeenCalledTimes(1);
	});

	it('start() is idempotent', () => {
		const hb = new Heartbeat(20_000);
		hb.start();
		hb.start();
		expect(mockHeartbeat).toHaveBeenCalledTimes(1);

		vi.advanceTimersByTime(20_000);
		expect(mockHeartbeat).toHaveBeenCalledTimes(2);

		hb.stop();
	});
});

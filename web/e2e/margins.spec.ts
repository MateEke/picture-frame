import { expect, test } from './fixtures';
import { currentSlide, splitImagesDir } from './helpers';

test.describe('kiosk margins', () => {
	test.describe('uneven', () => {
		test.use({
			viewport: { width: 1366, height: 768 },
			serverOptions: { slideshowInterval: '60s', margins: [10, 200, 90, 50] }
		});

		test('keep the photo, the overlay and the touch zones in the opening', async ({ kiosk }) => {
			await kiosk.goto();
			await kiosk.waitForImage();
			const opening = { x: 50, y: 10, width: 1116, height: 668 };
			for (const part of [kiosk.stage, kiosk.slideBottom, kiosk.slideTop, kiosk.touchNav]) {
				expect(await part.boundingBox()).toEqual(opening);
			}
			const overlay = await kiosk.overlay.boundingBox();
			if (!overlay) throw new Error('no overlay box');
			expect(overlay.x).toBe(50);
			expect(overlay.width).toBe(1116);
			expect(overlay.y + overlay.height).toBeCloseTo(678, 0);
			expect(await kiosk.rootFontSize()).toBeCloseTo(1116 / 85.375, 1);
		});
	});

	test.describe('portrait opening on a landscape screen', () => {
		test.use({
			viewport: { width: 1920, height: 1080 },
			serverOptions: { slideshowInterval: '60s', margins: [40, 560, 40, 560] }
		});

		test('lays out and pairs for the opening', async ({ kiosk }) => {
			await kiosk.goto();
			// The landscape seed photos don't fit a portrait opening, so they pair up, stacked.
			await expect.poll(() => kiosk.bottomPanes.count(), { timeout: 15_000 }).toBe(2);
			const first = await kiosk.bottomPanes.nth(0).boundingBox();
			const second = await kiosk.bottomPanes.nth(1).boundingBox();
			if (!first || !second) throw new Error('no pane box');
			expect(second.x).toBe(first.x);
			expect(second.y).toBeGreaterThanOrEqual(first.y + first.height);

			const clock = await kiosk.clockBlock.boundingBox();
			const readings = await kiosk.readings.boundingBox();
			expect(readings?.x).toBe(clock?.x);
		});
	});

	test.describe('none', () => {
		test.use({
			viewport: { width: 1366, height: 768 },
			serverOptions: { slideshowInterval: '60s' }
		});

		test('fill the screen, with the window size on the very first heartbeat', async ({
			kiosk,
			page
		}) => {
			// Without the size, a restarted backend shows one unpaired photo first.
			const firstBeat = page.waitForRequest(/\/api\/heartbeat/);
			await kiosk.goto();
			const query = new URL((await firstBeat).url()).searchParams;
			expect([query.get('width'), query.get('height')]).toEqual(['1366', '768']);

			await kiosk.waitForImage();
			expect(await kiosk.stage.boundingBox()).toEqual({ x: 0, y: 0, width: 1366, height: 768 });
			expect(await kiosk.rootFontSize()).toBe(16);
		});
	});

	test.describe('rotation', () => {
		test.use({
			viewport: { width: 1920, height: 1080 },
			serverOptions: { slideshowInterval: '60s', margins: [10, 20, 30, 40] }
		});

		test('keeps the margins on the same edges of the picture', async ({ kiosk, page }) => {
			await kiosk.goto();
			await kiosk.waitForImage();
			expect(await kiosk.stage.boundingBox()).toEqual({ x: 40, y: 10, width: 1860, height: 1040 });

			await page.setViewportSize({ width: 1080, height: 1920 });
			await expect
				.poll(() => kiosk.stage.boundingBox())
				.toEqual({ x: 40, y: 10, width: 1020, height: 1880 });
			await expect(kiosk.slideBottom).toHaveCSS('flex-direction', 'column');
		});
	});

	test.describe('live', () => {
		test.use({
			viewport: { width: 1920, height: 1080 },
			serverOptions: { slideshowInterval: '60s', seedDir: splitImagesDir() }
		});

		test('apply on save and settle on the current slide', async ({ kiosk, page, pf }) => {
			await kiosk.goto();
			await kiosk.waitForImage();

			const config = await (await page.request.get(`${pf.baseURL}/api/config`)).json();
			delete config.$schema;
			delete config.restart_pending;
			config.display.margins = { top: 40, right: 560, bottom: 40, left: 560 };
			const res = await page.request.put(`${pf.baseURL}/api/config`, { data: config });
			expect(await res.json()).toMatchObject({ restart_pending: false });

			await expect
				.poll(() => kiosk.stage.boundingBox())
				.toEqual({ x: 560, y: 40, width: 800, height: 1000 });
			const want = (await currentSlide(pf.baseURL)).map((name) => `/img/${name}?slide`);
			await expect
				.poll(
					() => kiosk.bottomPanes.evaluateAll((imgs) => imgs.map((img) => img.getAttribute('src'))),
					{ timeout: 15_000 }
				)
				.toEqual(want);
		});
	});

	test.describe('remote viewer', () => {
		test.use({
			viewport: { width: 400, height: 800 },
			serverOptions: { slideshowInterval: '60s', margins: [51, 100, 51, 100] }
		});

		test('gets the full page', async ({ kiosk, page, pf, browserName }) => {
			test.skip(browserName !== 'chromium', 'only Chromium resolves *.localhost by itself');
			await page.goto(`${pf.baseURL.replace('127.0.0.1', 'frame.localhost')}/kiosk`);
			await kiosk.waitForImage();
			expect(await kiosk.stage.boundingBox()).toEqual({ x: 0, y: 0, width: 400, height: 800 });
			await expect(kiosk.touchNav).toHaveCount(0);
		});
	});
});

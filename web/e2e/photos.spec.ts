import path from 'node:path';
import type { Page } from '@playwright/test';
import { expect, test } from './fixtures';
import { jpegSize, seedImagesDir } from './helpers';
import type { PhotosPage } from './pages/photos.page';

// A square source (seeds are landscape) so the no-crop test can assert it stays square.
const UPLOAD = path.join(seedImagesDir(), '..', 'square.jpg');
// Landscape pixels with an EXIF rotate-90 tag (displayed portrait).
const ROTATED = path.join(seedImagesDir(), '..', 'rotated.jpg');
const BULK = [UPLOAD, ROTATED, path.join(seedImagesDir(), 'blue.jpg')];

// Size of the stored image that appeared since `before`.
async function uploadedSize(page: Page, photos: PhotosPage, before: string[]) {
	const added = (await photos.thumbSrcs()).find((s) => !before.includes(s));
	if (!added) throw new Error('no new image appeared after upload');
	const res = await page.request.get(added);
	return jpegSize(await res.body());
}

test.describe('photos', () => {
	test.beforeEach(async ({ photos }) => {
		await photos.goto();
		await expect(photos.thumbs.first()).toBeVisible();
	});

	test('lists the seeded photos', async ({ photos }) => {
		await expect(photos.thumbs).toHaveCount(3);
	});

	test('badges the photo currently on screen', async ({ photos }) => {
		await expect(photos.onScreen).toBeVisible();
	});

	test('crops the upload to the chosen ratio', async ({ photos, page }) => {
		await photos.uploadInput.setInputFiles(UPLOAD);
		const before = await photos.thumbSrcs();
		await photos.cropperUpload.click(); // default 16:9
		await expect(photos.thumbs).toHaveCount(4);
		const { width, height } = await uploadedSize(page, photos, before);
		expect(width / height).toBeCloseTo(16 / 9, 1);
	});

	test('uploads without cropping at the original aspect ratio', async ({ photos, page }) => {
		await photos.uploadInput.setInputFiles(UPLOAD);
		const before = await photos.thumbSrcs();
		await photos.cropperUploadOriginal.click();
		await expect(photos.thumbs).toHaveCount(4);
		// Uncropped: the square seed stays square.
		const { width, height } = await uploadedSize(page, photos, before);
		expect(width).toBe(height);
	});

	test('bakes EXIF orientation on no-crop upload', async ({ photos, page }) => {
		// rotated.jpg is landscape pixels with an EXIF rotate-90 tag; the no-crop path
		// must bake it upright, else split-screen mis-reads it as landscape and crops it.
		await photos.uploadInput.setInputFiles(ROTATED);
		const before = await photos.thumbSrcs();
		await photos.cropperUploadOriginal.click();
		await expect(photos.thumbs).toHaveCount(4);
		const { width, height } = await uploadedSize(page, photos, before);
		expect(height).toBeGreaterThan(width);
	});

	test('adds several photos at once, skipping the cropper', async ({ photos }) => {
		const before = (await photos.thumbSrcs()).length;

		await photos.uploadInput.setInputFiles(BULK);

		await expect(photos.thumbs).toHaveCount(before + 3);
		await expect(photos.cropperUpload).toHaveCount(0);
	});

	test('Stop ends a batch, keeping what it already added', async ({ photos, page }) => {
		const before = (await photos.thumbSrcs()).length;
		// Hold each upload so there is room to press Stop mid-batch.
		await page.route('**/api/images', async (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			await new Promise((resolve) => setTimeout(resolve, 1200));
			await route.fallback();
		});

		await photos.uploadInput.setInputFiles(BULK);
		// Sync on the counter, not the panel: the panel shows before the first upload
		// starts, so clicking then races whichever photo happens to be in flight.
		await expect(photos.bulkCount).toHaveText('Adding photo 2 of 3');
		await photos.bulkStop.click();

		await expect(photos.bulkProgress).toHaveCount(0);
		await expect(photos.thumbs).toHaveCount(before + 1);
		await expect(page.getByText('Stopped. Added 1 photo')).toBeVisible();
	});

	test('gives up and says so when the frame stops accepting photos', async ({ photos, page }) => {
		const before = (await photos.thumbSrcs()).length;
		await page.route('**/api/images', async (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			await route.abort('connectionrefused');
		});

		await photos.uploadInput.setInputFiles(BULK);

		await expect(page.getByText('The frame stopped accepting photos')).toBeVisible();
		await expect(photos.bulkProgress).toHaveCount(0);
		await expect(photos.thumbs).toHaveCount(before);
	});

	test('leaving the page mid-batch stops it and still reports', async ({ photos, page }) => {
		await page.route('**/api/images', async (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			await new Promise((resolve) => setTimeout(resolve, 1200));
			await route.fallback();
		});

		await photos.uploadInput.setInputFiles(BULK);
		await expect(photos.bulkCount).toHaveText('Adding photo 2 of 3');
		// Client-side navigation, so the component unmounts rather than the tab reloading.
		await page.getByRole('link', { name: 'Dashboard' }).click();

		await expect(page.getByText('Stopped. Added 1 photo')).toBeVisible();
	});

	test('names the photos that did not make it, without ending the batch', async ({
		photos,
		page
	}) => {
		const before = (await photos.thumbSrcs()).length;
		let seen = 0;
		await page.route('**/api/images', async (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			seen++;
			// One refusal on its merits: the other two must still go up.
			if (seen === 2) return route.fulfill({ status: 415, body: 'nope' });
			await route.fallback();
		});

		await photos.uploadInput.setInputFiles(BULK);

		await expect(page.getByText('Added 2 photos')).toBeVisible();
		await expect(page.getByText(/Could not add .+\./)).toBeVisible();
		await expect(photos.thumbs).toHaveCount(before + 2);
	});

	test('remembers the chosen crop ratio across reloads', async ({ photos, page }) => {
		await photos.uploadInput.setInputFiles(UPLOAD);
		await photos.ratioChip('4:3').click();
		await expect(photos.ratioChip('4:3')).toHaveAttribute('aria-pressed', 'true');

		await page.reload();
		await expect(photos.thumbs.first()).toBeVisible();
		await photos.uploadInput.setInputFiles(UPLOAD);
		await expect(photos.ratioChip('4:3')).toHaveAttribute('aria-pressed', 'true');
		await expect(photos.ratioChip('16:9')).toHaveAttribute('aria-pressed', 'false');
	});

	test('opens and closes the lightbox', async ({ photos }) => {
		await photos.card('red.jpg').click();
		await expect(photos.lightbox).toBeVisible();
		await photos.lightboxClose.click();
		await expect(photos.lightbox).toBeHidden();
	});

	test('deletes a photo from the grid on hover', async ({ photos }, testInfo) => {
		// Per-card trash is hover-only; mobile deletes via bulk-delete instead.
		test.skip(testInfo.project.name === 'mobile-chromium', 'grid hover-delete is desktop-only');
		await photos.deletePhoto('red.jpg');
		await expect(photos.card('red.jpg')).toHaveCount(0);
		await expect(photos.thumbs).toHaveCount(2);
	});

	test('bulk-deletes selected photos', async ({ photos }) => {
		await photos.selectButton.click();
		await photos.card('red.jpg').click();
		await photos.card('green.jpg').click();
		await photos.bulkDelete.click();
		await photos.bulkConfirm.click();
		await expect(photos.thumbs).toHaveCount(1);
	});

	test('cancel leaves select mode', async ({ photos }) => {
		await photos.selectButton.click();
		await photos.selectCancel.click();
		await expect(photos.selectButton).toBeVisible();
	});

	test('arrange mode shows move controls and hides per-tile delete', async ({ photos }) => {
		await photos.arrangeButton.click();
		// Move buttons appear on the first seeded card.
		await expect(photos.moveDown('red.jpg')).toBeVisible();
		// Delete buttons are not rendered in arrange mode.
		await expect(photos.deleteButton('red.jpg')).toHaveCount(0);
		await photos.arrangeDone.click();
		await expect(photos.arrangeButton).toBeVisible();
	});

	test('reorders photos and persists across reload', async ({ photos, page }) => {
		await photos.arrangeButton.click();
		const before = await photos.cardOrder();
		await photos.moveDown(before[0]).click();
		await expect.poll(() => photos.cardOrder()).not.toEqual(before);
		const after = await photos.cardOrder();
		// Done flushes the pending save before we reload.
		await photos.arrangeDone.click();
		await page.reload();
		await expect(photos.thumbs.first()).toBeVisible();
		await expect.poll(() => photos.cardOrder()).toEqual(after);
	});

	test('reorders photos by dragging', async ({ photos, page }, testInfo) => {
		test.skip(testInfo.project.name === 'mobile-chromium', 'mouse drag is desktop-only');
		await photos.arrangeButton.click();
		const before = await photos.cardOrder();
		const from = await photos.card(before[0]).boundingBox();
		const to = await photos.card(before[1]).boundingBox();
		if (!from || !to) throw new Error('photo cards are not laid out');
		await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
		await page.mouse.down();
		await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 20 });
		// The drop only counts once the neighbour has slid into the freed slot.
		await expect
			.poll(async () => (await photos.card(before[1]).boundingBox())?.x)
			.toBeCloseTo(from.x, 0);
		await page.mouse.up();
		await expect.poll(() => photos.cardOrder()).toEqual([before[1], before[0], ...before.slice(2)]);
		await photos.arrangeDone.click();
		await page.reload();
		await expect(photos.thumbs.first()).toBeVisible();
		expect((await photos.cardOrder())[0]).toBe(before[1]);
	});

	test('Done commits the order to the server', async ({ photos, page }) => {
		const commits: string[] = [];
		page.on('request', (r) => {
			if (r.method() === 'PUT' && r.url().endsWith('/api/images/order')) {
				commits.push(r.postData() ?? '');
			}
		});
		await photos.arrangeButton.click();
		const before = await photos.cardOrder();
		await photos.moveDown(before[0]).click();
		await expect.poll(() => photos.cardOrder()).not.toEqual(before);
		await photos.arrangeDone.click();
		await expect(photos.arrangeButton).toBeVisible();
		expect(commits.some((b) => b.includes('"commit":true'))).toBe(true);
	});
});

// Separate group: the immich grid is empty, so the fs beforeEach doesn't apply.
test.describe('photos (immich backend)', () => {
	test.use({ serverOptions: { immich: true } });

	test('shows a read-only immich view', async ({ page, photos }) => {
		await page.goto('/admin/images');
		await expect(photos.immichStatus).toBeVisible();
		await expect(photos.immichSync).toBeVisible();
		await expect(photos.uploadInput).toHaveCount(0);
		await expect(photos.selectButton).toHaveCount(0);
	});
});

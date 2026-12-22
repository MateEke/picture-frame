import type { KioskMargins } from '#lib/api/types.gen.js';

/** The part of the window the kiosk draws in. */
export type Stage = {
	inset: string;
	portrait: boolean;
	rootPx: number;
};

// Smallest usable opening; mirrors config.MarginsConfig.Aspect in the backend.
const MIN_OPENING_PX = 100;

const NO_MARGINS: KioskMargins = { top: 0, right: 0, bottom: 0, left: 0 };

export function kioskStage(
	windowWidth: number,
	windowHeight: number,
	margins: KioskMargins = NO_MARGINS
): Stage {
	const usable =
		windowWidth - margins.left - margins.right >= MIN_OPENING_PX &&
		windowHeight - margins.top - margins.bottom >= MIN_OPENING_PX;
	const { top, right, bottom, left } = usable ? margins : NO_MARGINS;
	const width = windowWidth - left - right;
	const height = windowHeight - top - bottom;
	const portrait = height >= width;
	return {
		inset: `${top}px ${right}px ${bottom}px ${left}px`,
		portrait,
		rootPx: rootFontSize(width, height, portrait)
	};
}

// Rem scales with the opening: 16px at 1366x768. Landscape binds on the tighter of
// width (1366/16) and height (768/16), portrait on its width.
function rootFontSize(width: number, height: number, portrait: boolean): number {
	return portrait ? width / 48 : Math.min(width / 85.375, height / 48);
}

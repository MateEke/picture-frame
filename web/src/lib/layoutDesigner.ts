export type MagneticSnap = {
	value: number;
	target: number | null;
};

export type VisualStyle = {
	color: string;
	tone: string;
	shadow: string;
};

const toneColors: Record<string, string> = {
	none: 'transparent',
	dark: 'rgba(0, 0, 0, 0.4)',
	light: 'rgba(255, 255, 255, 0.65)',
	warm: 'rgba(68, 43, 26, 0.55)',
	cool: 'rgba(16, 40, 64, 0.55)'
};

const shadowValues: Record<string, string> = {
	none: 'none',
	soft: '0 2px 8px rgba(0, 0, 0, 0.45)',
	strong: '0 3px 14px rgba(0, 0, 0, 0.85)'
};

export function visualStyleCss(style: VisualStyle): string {
	const tone = toneColors[style.tone] ?? toneColors.none;
	const shadow = shadowValues[style.shadow] ?? shadowValues.soft;
	const framed = style.tone !== 'none';
	return [
		`color:${style.color}`,
		`background-color:${tone}`,
		`text-shadow:${shadow}`,
		framed ? 'padding:.55rem .8rem;border-radius:.75rem;backdrop-filter:blur(8px)' : ''
	]
		.filter(Boolean)
		.join(';');
}

export function magneticSnap(
	value: number,
	candidates: readonly number[],
	heldTarget: number | null,
	acquireDistance = 2,
	releaseDistance = 4.5
): MagneticSnap {
	if (heldTarget !== null && Math.abs(value - heldTarget) <= releaseDistance) {
		return { value: heldTarget, target: heldTarget };
	}

	let nearest: number | null = null;
	for (const candidate of candidates) {
		if (nearest === null || Math.abs(value - candidate) < Math.abs(value - nearest)) {
			nearest = candidate;
		}
	}
	if (nearest !== null && Math.abs(value - nearest) <= acquireDistance) {
		return { value: nearest, target: nearest };
	}
	return { value, target: null };
}

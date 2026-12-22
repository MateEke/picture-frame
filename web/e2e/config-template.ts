export type Margins = [top: number, right: number, bottom: number, left: number];

export type ConfigOptions = {
	port: number;
	imagesDir: string;
	/** bcrypt hash; gates the admin UI when set. */
	passwordHash?: string;
	/** Immich backend with a dummy (unreachable) share URL. */
	immich?: boolean;
	/** Hide the clock and date on the kiosk. */
	hideClockDate?: boolean;
	/** IANA timezone for the kiosk clock/date; empty follows the device. */
	timezone?: string;
	/** Daily screen schedule times, HH:MM. */
	scheduleOff?: string;
	scheduleOn?: string;
	/** Kiosk margins in px: top, right, bottom, left. */
	margins?: Margins;
	/** Drop all sensors and weather so the overlay can go fully empty. */
	minimalOverlay?: boolean;
	/** Slideshow dwell; defaults to the fast 2s the other specs rely on. */
	slideshowInterval?: string;
};

const EDGES = ['top', 'right', 'bottom', 'left'];

// Sentinel labels the kiosk spec asserts on.
export const LABELS = {
	outside: 'E2E Outside',
	inside: 'E2E Inside',
	humidity: 'E2E Humidity'
};

/** Per-test server config: fast slideshow, mock sensors, sentinel labels, mock weather. */
export function renderConfig(opts: ConfigOptions): string {
	const auth = opts.passwordHash ? `\n[auth]\npassword_hash = "${opts.passwordHash}"\n` : '';
	// Port 9 refuses fast, so the syncer errors without an external network call.
	const library = opts.immich
		? '\n[library]\nbackend = "immich"\n\n[library.immich]\nshare_url = "http://127.0.0.1:9/share/e2e"\n'
		: '';
	const displayExtra =
		(opts.hideClockDate ? 'hide_clock_date = true\n' : '') +
		(opts.timezone ? `timezone = "${opts.timezone}"\n` : '');
	const schedule =
		opts.scheduleOff || opts.scheduleOn
			? `[display.schedule]\noff_at = "${opts.scheduleOff ?? ''}"\non_at = "${opts.scheduleOn ?? ''}"\n`
			: '';
	const margins = opts.margins
		? `[display.margins]\n${opts.margins.map((px, i) => `${EDGES[i]} = ${px}\n`).join('')}`
		: '';
	const display = `[display]
blank_after = "20m"
${displayExtra}${schedule}${margins}`;
	const slideshow = `[slideshow]
interval   = "${opts.slideshowInterval ?? '2s'}"
images_dir = "${opts.imagesDir}"`;

	if (opts.minimalOverlay) {
		return `addr = "127.0.0.1:${opts.port}"

${display}
${slideshow}
${library}${auth}`;
	}

	return `addr = "127.0.0.1:${opts.port}"

${display}
[display.labels]
outside  = "${LABELS.outside}"
inside   = "${LABELS.inside}"
humidity = "${LABELS.humidity}"

${slideshow}

[[sensor]]
id            = "mock_inside"
type          = "mock"
role          = "inside"
poll_interval = "1s"

[[sensor.mock_reading]]
kind  = "temperature"
value = 22.0
delta = 0.5

[[sensor.mock_reading]]
kind  = "humidity"
value = 48.0
delta = -1.0

[[sensor.mock_reading]]
kind  = "motion"
value = 1.0

[[sensor]]
id            = "mock_outside"
type          = "mock"
role          = "outside"
poll_interval = "1s"

[[sensor.mock_reading]]
kind  = "temperature"
value = 5.0
delta = 0.0

[weather]
api_key        = ""
lat            = 51.5074
lon            = -0.1278
poll_interval  = "10m"
retry_interval = "30s"
units          = "metric"
${library}${auth}`;
}

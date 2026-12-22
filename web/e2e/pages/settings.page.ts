import type { Locator, Page } from '@playwright/test';

export class SettingsPage {
	readonly saveBar: Locator;
	readonly save: Locator;
	readonly discard: Locator;
	readonly issues: Locator;
	readonly labelOutside: Locator;
	readonly splitScreenSwitch: Locator;
	readonly hideClockDateSwitch: Locator;
	readonly timezone: Locator;
	readonly scheduleOff: Locator;
	readonly scheduleOn: Locator;
	readonly scheduleOffClear: Locator;
	readonly scheduleSummary: Locator;
	readonly rotation: Locator;
	readonly backend: Locator;
	readonly marginsError: Locator;
	readonly output: Locator;
	readonly outputList: Locator;
	readonly outputHint: Locator;
	readonly rotationHint: Locator;
	readonly weatherLat: Locator;
	readonly weatherApiKey: Locator;
	readonly sensorAdd: Locator;
	readonly dialogId: Locator;
	readonly dialogRole: Locator;
	readonly dialogSave: Locator;
	readonly dialogCancel: Locator;
	readonly libraryBackend: Locator;
	readonly libraryShareUrl: Locator;
	readonly mqttBroker: Locator;
	readonly mqttBrokerHint: Locator;
	readonly mqttBridgeSwitch: Locator;
	readonly mqttNodeId: Locator;
	readonly securityNew: Locator;
	readonly securityConfirm: Locator;
	readonly securityCurrent: Locator;
	readonly securitySave: Locator;
	readonly securityDisable: Locator;
	readonly securityMismatch: Locator;
	readonly securitySaveError: Locator;
	readonly securityDisableError: Locator;
	readonly restartNow: Locator;
	readonly restartDialog: Locator;
	readonly restartCancel: Locator;
	readonly autoUpdateSwitch: Locator;
	readonly updateHour: Locator;
	readonly githubRepo: Locator;
	readonly docs: Locator;
	readonly intervalValue: Locator;
	readonly intervalAmount: Locator;
	readonly intervalUnit: Locator;
	readonly intervalHint: Locator;
	readonly intervalError: Locator;
	readonly intervalThumb: Locator;
	readonly mockPollValue: Locator;
	readonly mqttStaleValue: Locator;
	readonly mqttStaleAmount: Locator;
	readonly mqttStaleThumb: Locator;
	readonly mockPollAmount: Locator;

	constructor(private readonly page: Page) {
		this.saveBar = page.getByTestId('settings-save-bar');
		this.save = page.getByTestId('settings-save');
		this.discard = page.getByTestId('settings-discard');
		this.issues = page.getByTestId('settings-issues');
		this.labelOutside = page.getByTestId('setting-label-outside');
		this.splitScreenSwitch = page.getByTestId('split-screen-switch');
		this.hideClockDateSwitch = page.getByTestId('hide-clock-date-switch');
		this.timezone = page.getByTestId('setting-timezone');
		this.scheduleOff = page.getByTestId('schedule-off');
		this.scheduleOn = page.getByTestId('schedule-on');
		this.scheduleOffClear = page.getByTestId('schedule-off-clear');
		this.scheduleSummary = page.getByTestId('schedule-summary');
		this.rotation = page.getByTestId('setting-rotation');
		this.backend = page.getByTestId('setting-backend');
		this.marginsError = page.getByText('Use whole pixels, 0 or more.', { exact: true });
		this.output = page.getByTestId('setting-output').getByRole('combobox');
		this.outputList = page
			.getByTestId('setting-output')
			.getByRole('button', { name: 'Show devices' });
		this.outputHint = page.getByTestId('setting-output-hint');
		this.rotationHint = page.getByTestId('setting-rotation-hint');
		this.weatherLat = page.getByTestId('setting-weather-lat');
		this.weatherApiKey = page.getByTestId('setting-weather-api-key');
		this.sensorAdd = page.getByTestId('sensor-add');
		this.dialogId = page.getByTestId('sensor-dialog-id');
		this.dialogRole = page.getByTestId('sensor-dialog-role');
		this.dialogSave = page.getByTestId('sensor-dialog-save');
		this.dialogCancel = page.getByTestId('sensor-dialog-cancel');
		this.libraryBackend = page.getByTestId('library-backend');
		this.libraryShareUrl = page.getByTestId('library-share-url');
		this.mqttBroker = page.getByTestId('mqtt-broker');
		this.mqttBrokerHint = page.getByTestId('mqtt-broker-hint');
		this.mqttBridgeSwitch = page.getByTestId('mqtt-bridge-switch');
		this.mqttNodeId = page.getByTestId('mqtt-node-id');
		this.securityNew = page.getByTestId('security-new');
		this.securityConfirm = page.getByTestId('security-confirm');
		this.securityCurrent = page.getByTestId('security-current');
		this.securitySave = page.getByTestId('security-save');
		this.securityDisable = page.getByTestId('security-disable');
		this.securityMismatch = page.getByTestId('security-mismatch');
		this.securitySaveError = page.getByTestId('security-save-error');
		this.securityDisableError = page.getByTestId('security-disable-error');
		this.restartNow = page.getByTestId('settings-restart-now');
		this.restartDialog = page.getByTestId('restart-dialog');
		this.restartCancel = page.getByTestId('restart-cancel');
		this.autoUpdateSwitch = page.getByTestId('auto-update-switch');
		this.updateHour = page.getByTestId('update-hour');
		this.githubRepo = page.getByTestId('github-repo');
		this.docs = page.getByTestId('settings-docs');
		this.intervalValue = page.getByTestId('slideshow-interval-value');
		this.intervalAmount = page.getByTestId('slideshow-interval-amount');
		this.intervalUnit = page.getByTestId('slideshow-interval-unit');
		this.intervalHint = page.getByTestId('slideshow-interval-hint');
		this.intervalError = page.getByTestId('slideshow-interval-error');
		this.intervalThumb = page.getByTestId('slideshow-interval-thumb');
		this.mockPollValue = page.getByTestId('mock-poll-value');
		this.mqttStaleValue = page.getByTestId('mqtt-stale-value');
		this.mqttStaleAmount = page.getByTestId('mqtt-stale-amount');
		this.mqttStaleThumb = page.getByTestId('mqtt-stale-thumb');
		this.mockPollAmount = page.getByTestId('mock-poll-amount');
	}

	sensorRow(id: string): Locator {
		return this.page.getByTestId(`sensor-row-${id}`);
	}

	sensorEdit(id: string): Locator {
		return this.page.getByTestId(`sensor-edit-${id}`);
	}

	sensorDelete(id: string): Locator {
		return this.page.getByTestId(`sensor-delete-${id}`);
	}

	async enterInterval(amount: string, unit: 'sec' | 'min' | 'hr'): Promise<void> {
		if (!(await this.intervalAmount.isVisible())) await this.intervalValue.click();
		await this.intervalAmount.fill(amount);
		await this.intervalUnit.selectOption(unit);
	}

	margin(edge: 'top' | 'right' | 'bottom' | 'left'): Locator {
		return this.page.getByTestId(`setting-margin-${edge}`);
	}

	async goto(): Promise<void> {
		await this.page.goto('/admin/settings');
		await this.labelOutside.waitFor();
	}

	// The trigger toggles, so only click when the section is collapsed.
	async openSection(value: string): Promise<void> {
		const trigger = this.page.getByTestId(`settings-section-${value}`);
		if ((await trigger.getAttribute('aria-expanded')) !== 'true') {
			await trigger.click();
		}
	}

	async revertSection(value: string): Promise<void> {
		await this.page.getByTestId(`settings-revert-${value}`).click();
	}

	async addSensor(id: string, role: string): Promise<void> {
		await this.sensorAdd.click();
		await this.dialogId.fill(id);
		await this.dialogRole.fill(role);
		await this.dialogSave.click();
	}
}

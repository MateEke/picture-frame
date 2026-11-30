<script lang="ts">
	import type { WeatherDto } from '#lib/api/types.gen.js';
	import { DURATIONS } from '#lib/duration.js';
	import SecretField from '#lib/SecretField.svelte';
	import DurationSlider from './DurationSlider.svelte';
	import Field from './Field.svelte';

	let {
		weather = $bindable(),
		savedWeather,
		units,
		weatherProviders,
		errors
	}: {
		weather: WeatherDto;
		savedWeather: WeatherDto;
		units: string[] | null;
		weatherProviders: string[] | null;
		errors?: { lat?: string; lon?: string };
	} = $props();

	// Open-Meteo needs no API key, so its field is hidden while it is selected.
	const isOpenMeteo = $derived(weather.provider === 'openmeteo');

	const providerLabels: Record<string, string> = {
		openmeteo: 'Open-Meteo (no API key)'
	};
</script>

<div class="space-y-4">
	<Field
		label="Provider"
		help="Auto uses OpenWeatherMap when an API key is set. Open-Meteo needs only coordinates."
		changed={weather.provider !== savedWeather.provider}
		onrevert={() => (weather.provider = savedWeather.provider)}
	>
		<select class="select" bind:value={weather.provider} data-testid="setting-weather-provider">
			<option value="">Auto (OpenWeatherMap)</option>
			{#each weatherProviders ?? ['openmeteo'] as provider (provider)}
				<option value={provider}>{providerLabels[provider] ?? provider}</option>
			{/each}
		</select>
	</Field>
	{#if !isOpenMeteo}
		<SecretField
			label="OpenWeatherMap API key"
			warningText="API key will be removed on save."
			bind:value={weather.api_key}
			bind:isSet={weather.api_key_set}
			wasSet={savedWeather.api_key_set}
			data-testid="setting-weather-api-key"
		/>
	{/if}
	<div class="grid grid-cols-1 gap-4 md:grid-cols-2">
		<Field
			label="Latitude"
			help={isOpenMeteo ? 'Required for Open-Meteo.' : undefined}
			error={errors?.lat}
			changed={weather.lat !== savedWeather.lat}
			onrevert={() => (weather.lat = savedWeather.lat)}
		>
			<input
				class="input"
				type="number"
				step="any"
				bind:value={weather.lat}
				data-testid="setting-weather-lat"
			/>
		</Field>
		<Field
			label="Longitude"
			help={isOpenMeteo ? 'Required for Open-Meteo.' : undefined}
			error={errors?.lon}
			changed={weather.lon !== savedWeather.lon}
			onrevert={() => (weather.lon = savedWeather.lon)}
		>
			<input class="input" type="number" step="any" bind:value={weather.lon} />
		</Field>
		<DurationSlider
			label="Poll interval"
			scale={DURATIONS.weatherPoll}
			testid="weather-poll"
			bind:value={weather.poll_interval}
			saved={savedWeather.poll_interval}
			changed={weather.poll_interval !== savedWeather.poll_interval}
			onrevert={() => (weather.poll_interval = savedWeather.poll_interval)}
		/>
		<DurationSlider
			label="Retry interval"
			help="First delay after a failed poll. Backs off up to the poll interval."
			scale={DURATIONS.weatherRetry}
			testid="weather-retry"
			bind:value={weather.retry_interval}
			saved={savedWeather.retry_interval}
			changed={weather.retry_interval !== savedWeather.retry_interval}
			onrevert={() => (weather.retry_interval = savedWeather.retry_interval)}
		/>
		<Field
			label="Units"
			changed={weather.units !== savedWeather.units}
			onrevert={() => (weather.units = savedWeather.units)}
		>
			<select class="select" bind:value={weather.units}>
				{#each units ?? ['standard', 'metric', 'imperial'] as u (u)}
					<option value={u}>{u}</option>
				{/each}
			</select>
		</Field>
	</div>
	{#if isOpenMeteo}
		<p class="text-surface-500 text-xs" data-testid="setting-weather-attribution">
			Weather data by <a
				class="anchor"
				href="https://open-meteo.com/"
				target="_blank"
				rel="noreferrer"
			>
				Open-Meteo.com
			</a> (CC BY 4.0).
		</p>
	{/if}
</div>

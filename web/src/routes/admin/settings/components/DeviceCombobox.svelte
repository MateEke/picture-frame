<script lang="ts">
	import { Combobox, Portal, useListCollection } from '@skeletonlabs/skeleton-svelte';
	import { CheckIcon, ChevronDownIcon } from '@lucide/svelte';

	let {
		value = $bindable(),
		options,
		placeholder = 'Select or type a device',
		autoLabel
	}: { value: string; options: string[]; placeholder?: string; autoLabel?: string } = $props();

	// Stands in for the empty value. Typed values are trimmed, so the leading space can't collide.
	const AUTO = ' auto';
	const label = (item: string) => (item === AUTO ? (autoLabel ?? '') : item);

	// Detected devices plus the configured value, so a device that isn't currently
	// present (unplugged, or set before this hardware was attached) is never dropped.
	const baseOptions = $derived([
		...(autoLabel ? [AUTO] : []),
		...[...new Set([...options, value].filter((v) => v.length > 0))].sort()
	]);

	// While open the input is a free search box; while closed it shows the committed
	// value. Selecting commits via onValueChange; typing a custom value commits on close.
	let open = $state(false);
	let typed = $state('');
	const items = $derived.by(() => {
		const q = open ? typed.trim().toLowerCase() : '';
		if (!q) return baseOptions;
		return baseOptions.filter((o) => label(o).toLowerCase().includes(q));
	});

	const collection = $derived(
		useListCollection({
			items,
			itemToString: label,
			itemToValue: (item) => item
		})
	);
</script>

<Combobox
	{collection}
	{placeholder}
	value={value ? [value] : autoLabel ? [AUTO] : []}
	inputValue={open ? typed : value || (autoLabel ?? '')}
	onInputValueChange={(e) => {
		// Only keystrokes: the input resets it makes on close must not clobber the typed text.
		if (e.reason === 'input-change') typed = e.inputValue;
	}}
	onValueChange={(e) => {
		typed = '';
		const picked = e.value[0];
		if (picked !== undefined) value = picked === AUTO ? '' : picked;
	}}
	onOpenChange={(e) => {
		open = e.open;
		if (e.open) return;
		// Commit a typed custom value that wasn't picked from the list. Escape discards it.
		const trimmed = typed.trim();
		if (trimmed.length > 0 && e.reason !== 'escape-key') value = trimmed;
		typed = '';
	}}
	allowCustomValue
	inputBehavior="autohighlight"
	class="w-full"
>
	<Combobox.Control>
		<Combobox.Input />
		<Combobox.Trigger aria-label="Show devices">
			<ChevronDownIcon size={18} />
		</Combobox.Trigger>
	</Combobox.Control>
	<Portal>
		<Combobox.Positioner>
			<Combobox.Content class="max-h-60 overflow-y-auto">
				{#each items as item (item)}
					<Combobox.Item {item}>
						<Combobox.ItemText>{label(item)}</Combobox.ItemText>
						<Combobox.ItemIndicator>
							<CheckIcon size={16} />
						</Combobox.ItemIndicator>
					</Combobox.Item>
				{/each}
			</Combobox.Content>
		</Combobox.Positioner>
	</Portal>
</Combobox>

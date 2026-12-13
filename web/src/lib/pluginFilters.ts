export type PluginSearchFilters = {
	query: string;
	category: string;
	status: 'all' | 'active' | 'inactive';
};

type SearchablePlugin = {
	name: string;
	category: string;
	description: string;
	enabled: boolean;
};

export function filterPlugins<T extends SearchablePlugin>(
	plugins: readonly T[],
	filters: PluginSearchFilters
): T[] {
	const query = filters.query.trim().toLocaleLowerCase();
	return plugins.filter((plugin) => {
		const matchesQuery =
			query.length === 0 ||
			`${plugin.name} ${plugin.category} ${plugin.description}`.toLocaleLowerCase().includes(query);
		const matchesCategory = filters.category === 'all' || plugin.category === filters.category;
		const matchesStatus =
			filters.status === 'all' || (filters.status === 'active' ? plugin.enabled : !plugin.enabled);
		return matchesQuery && matchesCategory && matchesStatus;
	});
}

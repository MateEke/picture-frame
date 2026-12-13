import { describe, expect, it } from 'vitest';
import { filterPlugins } from './pluginFilters';

const plugins = [
	{
		id: 'layout',
		name: 'Display layout',
		category: 'Design',
		description: 'Arrange the frame elements',
		enabled: true
	},
	{
		id: 'daily-quote',
		name: 'Daily quote',
		category: 'Content',
		description: 'Show a quote from a server',
		enabled: false
	},
	{
		id: 'temperature-history',
		name: 'Temperature history',
		category: 'Charts',
		description: 'Compare temperatures over time',
		enabled: true
	}
];

describe('filterPlugins', () => {
	it('searches names, categories and descriptions without case sensitivity', () => {
		expect(filterPlugins(plugins, { query: 'SERVER', category: 'all', status: 'all' })).toEqual([
			plugins[1]
		]);
		expect(filterPlugins(plugins, { query: 'charts', category: 'all', status: 'all' })).toEqual([
			plugins[2]
		]);
	});

	it('combines category and activation filters', () => {
		expect(filterPlugins(plugins, { query: '', category: 'Charts', status: 'active' })).toEqual([
			plugins[2]
		]);
		expect(filterPlugins(plugins, { query: '', category: 'Content', status: 'active' })).toEqual(
			[]
		);
	});

	it('ignores surrounding query whitespace and returns all items for empty filters', () => {
		expect(filterPlugins(plugins, { query: '  layout  ', category: 'all', status: 'all' })).toEqual(
			[plugins[0]]
		);
		expect(filterPlugins(plugins, { query: ' ', category: 'all', status: 'all' })).toEqual(plugins);
	});
});

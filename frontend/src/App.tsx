import { useEffect, useState } from 'react';
import { BatchDetail } from './pages/BatchDetail';
import { Batches } from './pages/Batches';
import { Dashboard } from './pages/Dashboard';
import { Failed } from './pages/Failed';
import { JobDetail } from './pages/JobDetail';
import { Jobs } from './pages/Jobs';
import { MetricDetail } from './pages/MetricDetail';
import { Metrics } from './pages/Metrics';
import { tagHref } from './components';

const links = [
	{ href: '#/', label: 'Dashboard' },
	{ href: '#/metrics', label: 'Metrics' },
	{ href: '#/pending', label: 'Pending' },
	{ href: '#/completed', label: 'Completed' },
	{ href: '#/failed', label: 'Failed' },
	{ href: '#/batches', label: 'Batches' },
];

function currentRoute(): string {
	return window.location.hash.replace(/^#/, '') || '/';
}

// decoded is null for a hand-edited hash that isn't valid percent-encoding.
function decoded(text: string): string | null {
	try {
		return decodeURIComponent(text);
	} catch {
		return null;
	}
}

function Page({ route, tag }: { route: string; tag: string }) {
	if (route === '/') {
		return <Dashboard />;
	}
	if (route === '/pending') {
		return <Jobs key={`pending?${tag}`} status="pending" tag={tag} />;
	}
	if (route === '/completed') {
		return <Jobs key={`completed?${tag}`} status="completed" tag={tag} />;
	}
	if (route === '/failed') {
		return <Failed key={tag} tag={tag} />;
	}
	if (route === '/batches') {
		return <Batches />;
	}
	if (route.startsWith('/batches/') && route.length > '/batches/'.length) {
		const id = decoded(route.slice('/batches/'.length));
		if (id !== null) {
			return <BatchDetail key={id} id={id} />;
		}
	}
	if (route === '/metrics') {
		return <Metrics key="jobs" kind="jobs" />;
	}
	if (route === '/metrics/queues') {
		return <Metrics key="queues" kind="queues" />;
	}
	for (const kind of ['jobs', 'queues'] as const) {
		const prefix = `/metrics/${kind}/`;
		if (route.startsWith(prefix) && route.length > prefix.length) {
			const name = decoded(route.slice(prefix.length));
			if (name !== null) {
				return <MetricDetail key={`${kind}/${name}`} kind={kind} name={name} />;
			}
		}
	}
	if (route.startsWith('/jobs/') && route.length > '/jobs/'.length) {
		const id = decoded(route.slice('/jobs/'.length));
		if (id !== null) {
			return <JobDetail key={id} id={id} />;
		}
	}

	return (
		<p className="text-sm">
			There is no such page.{' '}
			<a href="#/" className="text-blue-700 underline dark:text-blue-400">
				Go to the dashboard
			</a>
			.
		</p>
	);
}

export function App() {
	const [fullRoute, setRoute] = useState(currentRoute);
	// The query only carries the list filter; routes are matched on the path alone.
	const [route, query = ''] = fullRoute.split(/\?(.*)/s);
	const tag = ['/pending', '/completed', '/failed'].includes(route) ? (new URLSearchParams(query).get('tag') ?? '').trim() : '';

	useEffect(() => {
		const onHashChange = () => {
			setRoute(currentRoute());
			window.scrollTo(0, 0);
		};
		window.addEventListener('hashchange', onHashChange);

		return () => window.removeEventListener('hashchange', onHashChange);
	}, []);

	const active = route === '/metrics' || route.startsWith('/metrics/') ? '/metrics' : route.startsWith('/jobs/') ? null : route.startsWith('/batches/') ? '/batches' : route;

	return (
		<div className="min-h-screen bg-slate-50 text-slate-900 dark:bg-slate-950 dark:text-slate-100">
			<header className="border-b border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
				<div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-8 gap-y-2 px-4 py-3">
					<h1 className="font-mono text-base font-bold tracking-tight">queue-go</h1>
					<nav aria-label="Main">
						<ul className="flex flex-wrap gap-1 text-sm">
							{links.map((link) => {
								const current = active === link.href.slice(1);
								const path = link.href.slice(1);
								const href = path === '/pending' || path === '/completed' || path === '/failed' ? tagHref(path, tag) : link.href;

								return (
									<li key={link.href}>
										<a
											href={href}
											aria-current={current ? 'page' : undefined}
											className={`block rounded px-3 py-1.5 font-medium ${
												current
													? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
													: 'text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-300 dark:hover:bg-slate-800 dark:hover:text-white'
											}`}
										>
											{link.label}
										</a>
									</li>
								);
							})}
						</ul>
					</nav>
				</div>
			</header>
			<main className="mx-auto max-w-7xl px-4 py-6">
				<Page route={route} tag={tag} />
			</main>
		</div>
	);
}

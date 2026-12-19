import { useEffect, useRef, useState } from 'react';
import { BatchDetail } from './pages/BatchDetail';
import { Batches } from './pages/Batches';
import { Dashboard } from './pages/Dashboard';
import { Failed } from './pages/Failed';
import { JobDetail } from './pages/JobDetail';
import { Jobs } from './pages/Jobs';
import { MetricDetail } from './pages/MetricDetail';
import { Metrics } from './pages/Metrics';
import { getSupervisors, type SupervisorsOverview } from './api';
import { tagHref } from './components';
import { usePolling, type Polled } from './usePolling';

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

function Page({ route, tag, supervisors }: { route: string; tag: string; supervisors: Polled<SupervisorsOverview> }) {
	if (route === '/') {
		return <Dashboard supervisors={supervisors} />;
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
		<p>
			There is no such page.{' '}
			<a href="#/" className="qg-link" data-underline="true">
				Go to the dashboard
			</a>
			.
		</p>
	);
}

const stateLabels: Record<SupervisorsOverview['state'], string> = { running: 'Running', paused: 'Paused', inactive: 'Inactive' };

function State({ overview }: { overview: SupervisorsOverview }) {
	const count = overview.processes.reduce((n, process) => n + process.supervisors.length, 0);

	return (
		<p className="qg-state" data-state={overview.state} title="The status of queue-go's workers">
			<span className="qg-state-dot" aria-hidden="true" />
			<span>
				<span className="sr-only">Status: </span>
				{stateLabels[overview.state]}
				{count > 0 && ` · ${count} ${count === 1 ? 'supervisor' : 'supervisors'}`}
			</span>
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

	const supervisors = usePolling(getSupervisors, 3000);

	// On a narrow screen the tabs scroll sideways, so the current one is brought into view.
	const tabs = useRef<HTMLUListElement>(null);
	useEffect(() => {
		const show = () => tabs.current?.querySelector('[aria-current="page"]')?.scrollIntoView({ block: 'nearest', inline: 'center' });
		show();
		// The tabs widen when the embedded font replaces the fallback.
		void document.fonts.ready.then(show);
	}, [active]);

	return (
		<div className="qg-app">
			<header className="qg-band">
				<div className="mx-auto flex max-w-[84rem] flex-wrap items-end gap-x-10 px-4 pt-5 sm:px-8 lg:pt-7">
					<h1 className="qg-wordmark pb-4" aria-label="queue-go">
						queue<span>-</span>go
					</h1>
					<div className="order-2 ml-auto pb-3.5 lg:order-3">{supervisors.data && <State overview={supervisors.data} />}</div>
					<nav aria-label="Main" className="order-3 w-full lg:order-2 lg:w-auto">
						<ul ref={tabs} className="qg-tabs">
							{links.map((link) => {
								const path = link.href.slice(1);
								const href = path === '/pending' || path === '/completed' || path === '/failed' ? tagHref(path, tag) : link.href;

								return (
									<li key={link.href}>
										<a href={href} aria-current={active === path ? 'page' : undefined} className="qg-tab">
											{link.label}
										</a>
									</li>
								);
							})}
						</ul>
					</nav>
				</div>
			</header>
			<main className="mx-auto max-w-[84rem] px-4 py-8 sm:px-8">
				<Page route={route} tag={tag} supervisors={supervisors} />
			</main>
		</div>
	);
}

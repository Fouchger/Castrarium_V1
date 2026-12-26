// Prowlarr's Stats page (frontend/src/Indexer/Stats in
// https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md). Its "Active Apps" card needs
// connected apps, which Castrarium doesn't have (#347).
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import type { Indexer } from '@app/components/Indexers/shared';
import {
  Toolbar,
  ToolbarButton,
  ToolbarMenu,
  ToolbarSection,
} from '@app/components/Indexers/ui';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowPathIcon,
  CalendarIcon,
  FunnelIcon,
} from '@heroicons/react/24/solid';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Indexers.Stats', {
  stats: 'Stats',
  refresh: 'Refresh',
  period: 'Period',
  filter: 'Filter',
  all: 'All',
  lastDay: 'Last 24 Hours',
  lastWeek: 'Last 7 Days',
  lastMonth: 'Last 30 Days',
  activeIndexers: 'Active Indexers',
  totalQueries: 'Total Queries',
  totalGrabs: 'Total Grabs',
  responseTimes: 'Average Response Times (ms)',
  failureRate: 'Indexer Failure Rate',
  indexerQueries: 'Total Indexer Queries',
  indexerGrabs: 'Total Successful Grabs',
  agentQueries: 'Total User Agent Queries',
  agentGrabs: 'Total User Agent Grabs',
  hostQueries: 'Total Host Queries',
  hostGrabs: 'Total Host Grabs',
  queries: 'Average Queries',
  grabs: 'Average Grabs',
  search: 'Search Queries',
  feed: 'RSS Queries',
  test: 'Test Queries',
  noData: 'No data',
  loadFailed: 'Unable to load stats',
});

interface IndexerStat {
  indexerId: number;
  indexerName: string;
  numberOfQueries: number;
  numberOfGrabs: number;
  numberOfFailedQueries: number;
  numberOfFailedGrabs: number;
  numberOfSearchQueries: number;
  numberOfFeedQueries: number;
  numberOfTestQueries: number;
  averageResponseTime: number;
  averageGrabResponseTime: number;
}

interface NamedCount {
  name: string;
  queries: number;
  grabs: number;
}

interface Stats {
  indexers: IndexerStat[] | null;
  hosts: NamedCount[] | null;
  userAgents: NamedCount[] | null;
}

const colors = [
  '#3b82f6',
  '#f59e0b',
  '#10b981',
  '#ef4444',
  '#8b5cf6',
  '#06b6d4',
  '#ec4899',
  '#84cc16',
];

const periods = { all: 0, lastDay: 1, lastWeek: 7, lastMonth: 30 };

interface Bar {
  label: string;
  values: number[];
}

const Card = ({
  title,
  children,
  className = '',
}: {
  title: string;
  children: React.ReactNode;
  className?: string;
}) => (
  <section
    className={`rounded-md bg-white p-4 shadow dark:bg-gray-800 ${className}`}
  >
    <h3 className="mb-3 text-center font-bold">{title}</h3>
    {children}
  </section>
);

// BarChart draws horizontal bars; several values per label stack, named by
// series.
const BarChart = ({
  data,
  series,
  color,
  empty,
  format = (n) => `${n}`,
}: {
  data: Bar[];
  series?: string[];
  color?: string;
  empty: string;
  format?: (n: number) => string;
}) => {
  const total = (b: Bar) => b.values.reduce((a, n) => a + n, 0);
  const max = Math.max(1, ...data.map(total));
  if (!data.length) {
    return <p className="text-center text-gray-500">{empty}</p>;
  }
  return (
    <>
      {series && (
        <ul className="mb-2 flex flex-wrap justify-center gap-3 text-xs">
          {series.map((s, i) => (
            <li key={s} className="flex items-center gap-1">
              <span
                className="h-3 w-3 rounded-sm"
                style={{ background: colors[i] }}
              />
              {s}
            </li>
          ))}
        </ul>
      )}
      <ul>
        {data.map((b) => (
          <li key={b.label} className="mb-1 flex items-center gap-2 text-xs">
            <span className="w-32 truncate text-right" title={b.label}>
              {b.label}
            </span>
            <span className="flex h-4 flex-1">
              {b.values.map((v, i) => (
                <span
                  key={i}
                  title={`${series ? `${series[i]}: ` : ''}${format(v)}`}
                  style={{
                    width: `${(v / max) * 100}%`,
                    background: color ?? colors[i],
                  }}
                />
              ))}
            </span>
            <span className="w-14">{format(total(b))}</span>
          </li>
        ))}
      </ul>
    </>
  );
};

const Doughnut = ({
  data,
  empty,
}: {
  data: { label: string; value: number }[];
  empty: string;
}) => {
  const total = data.reduce((a, d) => a + d.value, 0);
  if (!total) {
    return <p className="text-center text-gray-500">{empty}</p>;
  }
  let at = 0;
  const stops = data.map((d, i) => {
    const from = at;
    at += (d.value / total) * 100;
    return `${colors[i % colors.length]} ${from}% ${at}%`;
  });
  return (
    <div className="flex items-center justify-center gap-6">
      <div
        className="h-40 w-40 flex-shrink-0 rounded-full"
        style={{
          background: `conic-gradient(${stops.join(', ')})`,
          mask: 'radial-gradient(circle, transparent 45%, black 46%)',
        }}
      />
      <ul className="text-xs">
        {data.map((d, i) => (
          <li key={d.label} className="flex items-center gap-1">
            <span
              className="h-3 w-3 rounded-sm"
              style={{ background: colors[i % colors.length] }}
            />
            {d.label}: {d.value}
          </li>
        ))}
      </ul>
    </div>
  );
};

const IndexersStats = () => {
  const intl = useIntl();
  const [period, setPeriod] = useState<keyof typeof periods>('all');
  const [indexerId, setIndexerId] = useState('all');
  // The start is fixed when the period is picked: recomputing it on every
  // render would change the request key each time.
  const [startDate, setStartDate] = useState('');
  const { data: indexers } = useSWR<Indexer[]>('/api/v1/indexer');
  const params = new URLSearchParams();
  if (startDate) {
    params.set('startDate', startDate);
  }
  if (indexerId !== 'all') {
    params.set('indexers', indexerId);
  }
  const { data, error, mutate, isValidating } = useSWR<Stats>(
    `/api/v1/indexer/stats?${params}`,
    { keepPreviousData: true }
  );

  const stats = data?.indexers ?? [];
  const sum = (key: 'numberOfQueries' | 'numberOfGrabs') =>
    stats.reduce((a, s) => a + s[key], 0);
  const empty = intl.formatMessage(messages.noData);
  const ranked = (bars: Bar[]) =>
    bars
      .filter((b) => b.values.some((v) => v > 0))
      .sort(
        (a, b) =>
          b.values.reduce((x, y) => x + y, 0) -
          a.values.reduce((x, y) => x + y, 0)
      );
  const named = (list: NamedCount[] | null | undefined, key: 'queries' | 'grabs') =>
    (list ?? [])
      .filter((h) => h[key] > 0)
      .map((h) => ({ label: h.name, value: h[key] }));
  const enabled = (indexers ?? []).filter((i) => i.enabled).length;

  return (
    <IndexersLayout title={intl.formatMessage(messages.stats)}>
      <Toolbar>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.refresh)}
            icon={ArrowPathIcon}
            spinning={isValidating}
            onClick={() => mutate()}
          />
        </ToolbarSection>
        <ToolbarSection>
          <ToolbarMenu
            label={intl.formatMessage(messages.period)}
            icon={CalendarIcon}
            selected={period}
            onSelect={(key) => {
              const days = periods[key as keyof typeof periods];
              setPeriod(key as keyof typeof periods);
              setStartDate(
                days
                  ? new Date(Date.now() - days * 86400000).toISOString()
                  : ''
              );
            }}
            options={(
              ['all', 'lastDay', 'lastWeek', 'lastMonth'] as const
            ).map((key) => ({
              key,
              label: intl.formatMessage(messages[key]),
            }))}
          />
          <ToolbarMenu
            label={intl.formatMessage(messages.filter)}
            icon={FunnelIcon}
            selected={indexerId}
            onSelect={setIndexerId}
            options={[
              { key: 'all', label: intl.formatMessage(messages.all) },
              ...(indexers ?? []).map((i) => ({
                key: `${i.id}`,
                label: i.name,
              })),
            ]}
          />
        </ToolbarSection>
      </Toolbar>

      {!data && !error && <LoadingSpinner />}
      {error && (
        <p className="mt-6 text-center text-red-500">
          {intl.formatMessage(messages.loadFailed)}
        </p>
      )}
      {data && (
        <div className="mt-4 grid gap-4 lg:grid-cols-6">
          {[
            [messages.activeIndexers, enabled],
            [messages.totalQueries, sum('numberOfQueries')],
            [messages.totalGrabs, sum('numberOfGrabs')],
          ].map(([title, value]) => (
            <Card
              key={(title as typeof messages.stats).id}
              title={intl.formatMessage(title as typeof messages.stats)}
              className="lg:col-span-2"
            >
              <p className="text-center text-5xl font-bold">
                {value as number}
              </p>
            </Card>
          ))}
          <Card
            title={intl.formatMessage(messages.responseTimes)}
            className="lg:col-span-6"
          >
            <BarChart
              empty={empty}
              series={[
                intl.formatMessage(messages.queries),
                intl.formatMessage(messages.grabs),
              ]}
              data={ranked(
                stats.map((s) => ({
                  label: s.indexerName,
                  values: [s.averageResponseTime, s.averageGrabResponseTime],
                }))
              )}
            />
          </Card>
          <Card
            title={intl.formatMessage(messages.failureRate)}
            className="lg:col-span-6"
          >
            <BarChart
              empty={empty}
              color="#f59e0b"
              format={(n) => `${Math.round(n)}%`}
              data={ranked(
                stats.map((s) => ({
                  label: s.indexerName,
                  values: [
                    ((s.numberOfFailedQueries + s.numberOfFailedGrabs) /
                      Math.max(1, s.numberOfQueries + s.numberOfGrabs)) *
                      100,
                  ],
                }))
              )}
            />
          </Card>
          <Card
            title={intl.formatMessage(messages.indexerQueries)}
            className="lg:col-span-3"
          >
            <BarChart
              empty={empty}
              series={[
                intl.formatMessage(messages.search),
                intl.formatMessage(messages.feed),
                intl.formatMessage(messages.test),
              ]}
              data={ranked(
                stats.map((s) => ({
                  label: s.indexerName,
                  values: [
                    s.numberOfSearchQueries,
                    s.numberOfFeedQueries,
                    s.numberOfTestQueries,
                  ],
                }))
              )}
            />
          </Card>
          <Card
            title={intl.formatMessage(messages.indexerGrabs)}
            className="lg:col-span-3"
          >
            <BarChart
              empty={empty}
              data={ranked(
                stats.map((s) => ({
                  label: s.indexerName,
                  values: [s.numberOfGrabs - s.numberOfFailedGrabs],
                }))
              )}
            />
          </Card>
          {(
            [
              [messages.agentQueries, data.userAgents, 'queries'],
              [messages.agentGrabs, data.userAgents, 'grabs'],
            ] as const
          ).map(([title, list, key]) => (
            <Card
              key={title.id}
              title={intl.formatMessage(title)}
              className="lg:col-span-3"
            >
              <BarChart
                empty={empty}
                data={named(list, key).map((d) => ({
                  label: d.label,
                  values: [d.value],
                }))}
              />
            </Card>
          ))}
          {(
            [
              [messages.hostQueries, data.hosts, 'queries'],
              [messages.hostGrabs, data.hosts, 'grabs'],
            ] as const
          ).map(([title, list, key]) => (
            <Card
              key={title.id}
              title={intl.formatMessage(title)}
              className="lg:col-span-3"
            >
              <Doughnut empty={empty} data={named(list, key)} />
            </Card>
          ))}
        </div>
      )}
    </IndexersLayout>
  );
};

export default IndexersStats;

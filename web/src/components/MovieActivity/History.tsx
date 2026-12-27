import Badge from '@app/components/Common/Badge';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { FormattedRelativeTime, useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.MovieActivity.History', {
  history: 'History',
  empty: 'No history yet.',
  movie: 'Title',
  event: 'Event',
  quality: 'Quality',
  date: 'Date',
  grabbed: 'Grabbed',
  imported: 'Imported',
  failed: 'Failed',
  deleted: 'Deleted',
  renamed: 'Renamed',
});

interface HistoryEntry {
  id: number;
  movieTitle?: string;
  seriesTitle?: string;
  sourceTitle: string;
  eventType: 'grabbed' | 'imported' | 'failed' | 'deleted' | 'renamed';
  quality: string;
  createdAt: string;
}

const eventBadge: Record<
  HistoryEntry['eventType'],
  'primary' | 'success' | 'danger' | 'warning'
> = {
  grabbed: 'primary',
  imported: 'success',
  failed: 'danger',
  deleted: 'warning',
  renamed: 'primary',
};

const History = () => {
  const intl = useIntl();
  const { data: history } = useSWR<HistoryEntry[]>('/api/v1/history', {
    refreshInterval: 15000,
  });
  const title = intl.formatMessage(messages.history);

  return (
    <>
      <PageTitle title={title} />
      <Header>{title}</Header>
      <div className="mt-4">
        {!history ? (
          <LoadingSpinner />
        ) : history.length === 0 ? (
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-gray-300 text-left text-sm text-gray-600 dark:border-gray-700 dark:text-gray-400">
                <th className="py-2">{intl.formatMessage(messages.movie)}</th>
                <th className="py-2">{intl.formatMessage(messages.event)}</th>
                <th className="py-2">{intl.formatMessage(messages.quality)}</th>
                <th className="py-2">{intl.formatMessage(messages.date)}</th>
              </tr>
            </thead>
            <tbody>
              {history.map((h) => (
                <tr key={h.id} className="border-b border-gray-200 dark:border-gray-800">
                  <td className="py-2">{h.movieTitle ?? h.seriesTitle ?? h.sourceTitle}</td>
                  <td className="py-2">
                    <Badge badgeType={eventBadge[h.eventType]}>
                      {intl.formatMessage(messages[h.eventType])}
                    </Badge>
                  </td>
                  <td className="py-2">{h.quality}</td>
                  <td className="py-2">
                    <FormattedRelativeTime
                      value={Math.round(
                        (new Date(h.createdAt).getTime() - Date.now()) / 1000
                      )}
                      numeric="auto"
                      updateIntervalInSeconds={60}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
};

export default History;

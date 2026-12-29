import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import TvdbAttribution from '@app/components/TvdbAttribution';
import defineMessages from '@app/utils/defineMessages';
import type React from 'react';
import { FormattedRelativeTime, useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings.SettingsAbout', {
  about: 'About',
  aboutseerr: 'About Castrarium',
  version: 'Version',
  totalmedia: 'Total Media',
  totalrequests: 'Total Requests',
  appDataPath: 'Data Directory',
  timezone: 'Time Zone',
  uptodate: 'Up to Date',
  outofdate: 'Out of Date',
  gettingsupport: 'Getting Support',
  documentation: 'Documentation',
  githubdiscussions: 'GitHub Discussions',
  'Releases.releases': 'Releases',
  'Releases.latestversion': 'Latest',
  'Releases.viewchangelog': 'View Changelog',
  'Releases.releasedataMissing': 'Release data is currently unavailable.',
});

interface AboutRelease {
  tagName: string;
  name: string;
  url: string;
  publishedAt: string;
  prerelease: boolean;
}

interface AboutData {
  commitSha: string;
  latestCommitSha?: string;
  updateAvailable: boolean;
  totalMediaItems: number;
  totalRequests: number;
  dataDirectory: string;
  timeZone: string;
  releases: AboutRelease[];
}

const REPO_URL = 'https://github.com/Fouchger/Castrarium';

const InfoRow = ({
  label,
  children,
}: {
  label: React.ReactNode;
  children: React.ReactNode;
}) => (
  <div className="flex flex-col py-2 sm:flex-row sm:items-center">
    <span className="w-full flex-shrink-0 text-sm text-gray-400 sm:w-56">
      {label}
    </span>
    <span className="mt-1 w-full min-w-0 truncate text-gray-900 dark:text-white sm:mt-0">
      {children}
    </span>
  </div>
);

const SettingsAbout = () => {
  const intl = useIntl();
  const { data } = useSWR<AboutData>('/api/v1/settings/about');

  return (
    <>
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.about)}</h3>
      </div>

      <div className="mb-6">
        <TvdbAttribution />
      </div>

      <div className="mb-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
        <h3 className="mb-4 text-lg font-medium text-gray-900 dark:text-white">
          {intl.formatMessage(messages.aboutseerr)}
        </h3>
        <div className="divide-y divide-gray-300 dark:divide-gray-700">
          <InfoRow label={intl.formatMessage(messages.version)}>
            {data ? (
              <span className="flex items-center space-x-2">
                <code className="truncate">
                  {data.commitSha === 'local'
                    ? data.commitSha
                    : data.commitSha.slice(0, 7)}
                </code>
                <Badge badgeType={data.updateAvailable ? 'warning' : 'success'}>
                  {intl.formatMessage(
                    data.updateAvailable
                      ? messages.outofdate
                      : messages.uptodate
                  )}
                </Badge>
              </span>
            ) : (
              <LoadingSpinner />
            )}
          </InfoRow>
          <InfoRow label={intl.formatMessage(messages.totalmedia)}>
            {data?.totalMediaItems ?? '-'}
          </InfoRow>
          <InfoRow label={intl.formatMessage(messages.totalrequests)}>
            {data?.totalRequests ?? '-'}
          </InfoRow>
          <InfoRow label={intl.formatMessage(messages.appDataPath)}>
            {data?.dataDirectory ?? '-'}
          </InfoRow>
          <InfoRow label={intl.formatMessage(messages.timezone)}>
            {data?.timeZone ?? '-'}
          </InfoRow>
        </div>
      </div>

      <div className="mb-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
        <h3 className="mb-4 text-lg font-medium text-gray-900 dark:text-white">
          {intl.formatMessage(messages.gettingsupport)}
        </h3>
        <div className="divide-y divide-gray-300 dark:divide-gray-700">
          <InfoRow label={intl.formatMessage(messages.documentation)}>
            <a
              href={REPO_URL}
              target="_blank"
              rel="noreferrer"
              className="text-indigo-400 hover:underline"
            >
              {REPO_URL}
            </a>
          </InfoRow>
          <InfoRow label={intl.formatMessage(messages.githubdiscussions)}>
            <a
              href={`${REPO_URL}/discussions`}
              target="_blank"
              rel="noreferrer"
              className="text-indigo-400 hover:underline"
            >
              {`${REPO_URL}/discussions`}
            </a>
          </InfoRow>
        </div>
      </div>

      <div className="mb-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
        <h3 className="mb-4 text-lg font-medium text-gray-900 dark:text-white">
          {intl.formatMessage(messages['Releases.releases'])}
        </h3>
        {!data ? (
          <LoadingSpinner />
        ) : !data.releases?.length ? (
          <p className="text-sm text-gray-500 dark:text-gray-400">
            {intl.formatMessage(messages['Releases.releasedataMissing'])}
          </p>
        ) : (
          <ul className="divide-y divide-gray-300 dark:divide-gray-700">
            {data.releases.map((release, index) => {
              const diffInDays = Math.round(
                (new Date(release.publishedAt).getTime() - Date.now()) /
                  (1000 * 60 * 60 * 24)
              );
              return (
                <li
                  key={release.tagName}
                  className="flex flex-col items-start justify-between py-3 sm:flex-row sm:items-center"
                >
                  <div className="flex min-w-0 flex-col sm:flex-row sm:items-center sm:space-x-3">
                    <span className="flex-shrink-0 text-xs text-gray-400">
                      <FormattedRelativeTime
                        value={diffInDays}
                        unit="day"
                        numeric="auto"
                      />
                    </span>
                    <span className="truncate font-bold text-gray-900 dark:text-white">
                      {release.name}
                    </span>
                    {index === 0 && (
                      <Badge badgeType="success">
                        {intl.formatMessage(messages['Releases.latestversion'])}
                      </Badge>
                    )}
                  </div>
                  <a
                    href={release.url}
                    target="_blank"
                    rel="noreferrer"
                    className="mt-2 flex-shrink-0 sm:mt-0"
                  >
                    <Button buttonType="primary">
                      {intl.formatMessage(messages['Releases.viewchangelog'])}
                    </Button>
                  </a>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </>
  );
};

export default SettingsAbout;

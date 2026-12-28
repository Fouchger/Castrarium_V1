import {
  aliasGroups,
  aliasMessages,
  installScript,
} from '@app/components/Settings/SettingsDocker/aliases';
import CopyButton from '@app/components/Settings/CopyButton';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Settings.SettingsDocker.AliasList', {
  title: 'Shell aliases',
  description:
    'Short commands for managing this install from a bash shell on the Docker host. They only act on Castrarium, except ddf, which reports on all of Docker.',
  install: 'Install',
  installHelp:
    'Open a shell in the folder that holds docker-compose.yml, then copy and paste this. Run it again after a Castrarium update to pick up changes. To remove them, delete ~/.castrarium_aliases and its line in ~/.bashrc.',
  showScript: 'Show the install script',
  copied: 'Copied to clipboard.',
});

const AliasList = () => {
  const intl = useIntl();
  const copied = intl.formatMessage(messages.copied);

  return (
    <div className="mt-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
      <h3 className="mb-2 text-lg font-medium text-gray-900 dark:text-white">
        {intl.formatMessage(messages.title)}
      </h3>
      <p className="mb-4 text-sm text-gray-600 dark:text-gray-400">
        {intl.formatMessage(messages.description)}
      </p>

      <h4 className="font-medium text-gray-900 dark:text-white">
        {intl.formatMessage(messages.install)}
      </h4>
      <p className="mb-2 text-sm text-gray-600 dark:text-gray-400">
        {intl.formatMessage(messages.installHelp)}
      </p>
      <div className="mb-4 flex items-start">
        <details className="min-w-0 flex-1 text-sm">
          <summary className="cursor-pointer py-2">
            {intl.formatMessage(messages.showScript)}
          </summary>
          <pre className="overflow-x-auto rounded bg-gray-900 p-3 text-xs text-gray-200">
            {installScript}
          </pre>
        </details>
        <CopyButton textToCopy={installScript} toastMessage={copied} />
      </div>

      {aliasGroups.map((group) => (
        <div key={group.title} className="mt-4">
          <h4 className="mb-2 font-medium text-gray-900 dark:text-white">
            {intl.formatMessage(aliasMessages[group.title])}
          </h4>
          <ul className="space-y-3">
            {group.aliases.map((alias) => (
              <li key={alias.name}>
                <div className="text-sm text-gray-600 dark:text-gray-400">
                  <code className="mr-2 font-bold text-gray-900 dark:text-white">
                    {alias.name}
                  </code>
                  {intl.formatMessage(aliasMessages[alias.name])}
                </div>
                <div className="mt-1 flex items-center">
                  <code className="min-w-0 flex-1 overflow-x-auto whitespace-nowrap rounded bg-gray-900 px-2 py-2 text-xs text-gray-200">
                    {alias.command}
                  </code>
                  <CopyButton
                    textToCopy={alias.command}
                    toastMessage={copied}
                  />
                </div>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
};

export default AliasList;

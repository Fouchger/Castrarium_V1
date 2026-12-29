import EmbyLogo from '@app/assets/services/emby-icon-only.svg';
import JellyfinLogo from '@app/assets/services/jellyfin-icon.svg';
import PlexLogo from '@app/assets/services/plex.svg';
import Button from '@app/components/Common/Button';
import ImageFader from '@app/components/Common/ImageFader';
import PageTitle from '@app/components/Common/PageTitle';
import LanguagePicker from '@app/components/Layout/LanguagePicker';
import SettingsFolders from '@app/components/Settings/SettingsFolders';
import SettingsGluetun from '@app/components/Settings/SettingsGluetun';
import SettingsQbittorrent from '@app/components/Settings/SettingsQbittorrent';
import SettingsEmbySetup from '@app/components/Setup/SettingsEmbySetup';
import SettingsJellyfinSetup from '@app/components/Setup/SettingsJellyfinSetup';
import SettingsPlexSetup from '@app/components/Setup/SettingsPlexSetup';
import SetupEmbyLogin from '@app/components/Setup/SetupEmbyLogin';
import SetupJellyfinLogin from '@app/components/Setup/SetupJellyfinLogin';
import SetupLogin from '@app/components/Setup/SetupLogin';
import SetupSteps from '@app/components/Setup/SetupSteps';
import useSettings from '@app/hooks/useSettings';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import Image from 'next/image';
import { useRouter } from 'next/router';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

// A trimmed port of upstream's Setup wizard: Plex, Jellyfin (#296) and Emby
// (#297) are all wired up. External Folders,
// Gluetun (VPN) and qBittorrent each get their own step, reusing the same
// admin Settings panels — all three are skippable, not required, since not
// every install maps extra drives or runs the downloaders profile. The
// final step ("Configure Services") has no Radarr/Sonarr integration to
// configure yet (tracked separately as #15), so it's just a closing step.
const messages = defineMessages('components.Setup', {
  welcome: 'Welcome to Castrarium',
  subtitle: 'Get started by choosing your media server',
  configjellyfin: 'Configure Jellyfin',
  configplex: 'Configure Plex',
  configemby: 'Configure Emby',
  setup: 'Setup',
  finish: 'Finish Setup',
  finishing: 'Finishing…',
  continue: 'Continue',
  skip: 'Skip for now',
  servertype: 'Choose Server Type',
  signin: 'Sign In',
  setuptoken: 'Setup token',
  setuptokentip:
    'Shown in the Castrarium log: docker compose logs app | grep "setup token"',
  configuremediaserver: 'Configure Media Server',
  configureexternalfolders: 'Folders',
  externalfoldersnote:
    'Optional: map any host folders you want Castrarium and/or qBittorrent to use \u2014 for example separate drives for movies, TV or downloads \u2014 and say what each one holds. Skip this if your library will live on the drive you already picked during install, or you want to set this up later from Settings. There is no music library yet, so a folder mapped for music has nothing in Castrarium to use it.',
  configuregluetun: 'Configure VPN',
  configureqbittorrent: 'Configure qBittorrent',
  gluetunnote:
    'Optional: qBittorrent routes all of its traffic through this VPN. Skip this if you don\u2019t want to use the downloaders (Gluetun + qBittorrent) at all.',
  configureservices: 'Configure Services',
  servicesnote:
    'Download automation (Radarr/Sonarr) is not part of this build yet. You can finish setup now and configure it later once that feature lands.',
});

const Setup = () => {
  const intl = useIntl();
  const [isUpdating, setIsUpdating] = useState(false);
  const [currentStep, setCurrentStep] = useState(1);
  const [serverType, setServerType] = useState<'plex' | 'jellyfin' | 'emby'>(
    'plex'
  );
  const router = useRouter();
  const settings = useSettings();
  const setupToken = useRef('');

  // The first sign-in claims the install and carries the setup token. It goes
  // to this app's sign-in routes only, never to plex.tv.
  useEffect(() => {
    const interceptor = axios.interceptors.request.use((config) => {
      if (config.url?.startsWith('/api/v1/auth/')) {
        config.headers.set('X-Setup-Token', setupToken.current);
      }
      return config;
    });
    return () => axios.interceptors.request.eject(interceptor);
  }, []);

  const mediaServerSettingsPath =
    serverType === 'jellyfin'
      ? '/api/v1/settings/jellyfin'
      : serverType === 'emby'
        ? '/api/v1/settings/emby'
        : '/api/v1/settings/plex';
  const { data: mediaServerSettings } = useSWR<{ libraries: { enabled: boolean }[] }>(
    currentStep === 3 ? mediaServerSettingsPath : null
  );
  const mediaServerSettingsComplete = !!mediaServerSettings?.libraries?.some(
    (library) => library.enabled
  );

  const { data: backdrops } = useSWR<string[]>('/api/v1/backdrops', {
    refreshInterval: 0,
    refreshWhenHidden: false,
    revalidateOnFocus: false,
  });

  useEffect(() => {
    if (settings.currentSettings.initialized) {
      router.push('/');
    }
  }, [settings.currentSettings.initialized, router]);

  const finishSetup = async () => {
    setIsUpdating(true);
    try {
      const response = await axios.post<{ initialized: boolean }>(
        '/api/v1/settings/initialize'
      );
      if (response.data.initialized) {
        mutate('/api/v1/settings/public');
        router.push('/');
      }
    } finally {
      setIsUpdating(false);
    }
  };

  if (settings.currentSettings.initialized) return <></>;

  return (
    <div className="relative flex min-h-screen flex-col justify-center bg-gray-900 py-12">
      <PageTitle title={intl.formatMessage(messages.setup)} />
      <ImageFader
        backgroundImages={
          backdrops?.map(
            (backdrop) => `https://image.tmdb.org/t/p/original${backdrop}`
          ) ?? []
        }
      />
      <div className="absolute right-4 top-4 z-50">
        <LanguagePicker />
      </div>
      <div className="relative z-40 px-4 sm:mx-auto sm:w-full sm:max-w-6xl">
        <div className="relative mb-10 h-48 max-w-full sm:mx-auto sm:h-64 sm:max-w-md">
          <Image src="/logo_stacked.svg" alt="Logo" fill />
        </div>
        <nav className="relative z-50">
          <ul
            className="divide-y divide-gray-600 rounded-md border border-gray-600 bg-gray-800/50 md:flex md:divide-y-0"
            style={{ backdropFilter: 'blur(5px)' }}
          >
            <SetupSteps
              stepNumber={1}
              description={intl.formatMessage(messages.servertype)}
              active={currentStep === 1}
              completed={currentStep > 1}
            />
            <SetupSteps
              stepNumber={2}
              description={intl.formatMessage(messages.signin)}
              active={currentStep === 2}
              completed={currentStep > 2}
            />
            <SetupSteps
              stepNumber={3}
              description={intl.formatMessage(messages.configuremediaserver)}
              active={currentStep === 3}
              completed={currentStep > 3}
            />
            <SetupSteps
              stepNumber={4}
              description={intl.formatMessage(messages.configureexternalfolders)}
              active={currentStep === 4}
              completed={currentStep > 4}
            />
            <SetupSteps
              stepNumber={5}
              description={intl.formatMessage(messages.configuregluetun)}
              active={currentStep === 5}
              completed={currentStep > 5}
            />
            <SetupSteps
              stepNumber={6}
              description={intl.formatMessage(messages.configureqbittorrent)}
              active={currentStep === 6}
              completed={currentStep > 6}
            />
            <SetupSteps
              stepNumber={7}
              description={intl.formatMessage(messages.configureservices)}
              active={currentStep === 7}
              isLastStep
            />
          </ul>
        </nav>
        <div className="mt-10 w-full rounded-md border border-gray-600 bg-gray-800/50 p-4 text-white">
          {currentStep === 1 && (
            <div className="flex flex-col items-center pb-6">
              <div className="mb-2 flex justify-center text-xl font-bold">
                {intl.formatMessage(messages.welcome)}
              </div>
              <div className="mb-2 flex justify-center pb-6 text-sm">
                {intl.formatMessage(messages.subtitle)}
              </div>
              <div className="grid grid-cols-3">
                <div className="flex flex-col divide-y divide-gray-600 rounded-l border border-gray-600 py-2">
                  <div className="mb-2 flex flex-1 items-center justify-center px-2 py-2">
                    <JellyfinLogo className="h-10" />
                  </div>
                  <div className="px-2 pt-2">
                    <button
                      onClick={() => {
                        setServerType('jellyfin');
                        setCurrentStep(2);
                      }}
                      className="button-md relative z-10 inline-flex h-full w-full items-center justify-center rounded-md border border-gray-600 bg-transparent px-4 py-2 text-sm font-medium leading-5 text-white transition duration-150 ease-in-out hover:z-20 hover:border-gray-200 focus:z-20 focus:border-gray-100 focus:outline-none active:border-gray-100"
                    >
                      {intl.formatMessage(messages.configjellyfin)}
                    </button>
                  </div>
                </div>
                <div className="flex flex-col divide-y divide-gray-600 border-y border-gray-600 py-2">
                  <div className="mb-2 flex flex-1 items-center justify-center px-2 py-2">
                    <PlexLogo className="h-8" />
                  </div>
                  <div className="px-2 pt-2">
                    <button
                      onClick={() => {
                        setServerType('plex');
                        setCurrentStep(2);
                      }}
                      className="button-md relative z-10 inline-flex h-full w-full items-center justify-center rounded-md border border-gray-600 bg-transparent px-4 py-2 text-sm font-medium leading-5 text-white transition duration-150 ease-in-out hover:z-20 hover:border-gray-200 focus:z-20 focus:border-gray-100 focus:outline-none active:border-gray-100"
                    >
                      {intl.formatMessage(messages.configplex)}
                    </button>
                  </div>
                </div>
                <div className="flex flex-col divide-y divide-gray-600 rounded-r border border-gray-600 py-2">
                  <div className="mb-2 flex flex-1 items-center justify-center px-2 py-2">
                    <EmbyLogo className="h-9" />
                  </div>
                  <div className="px-2 pt-2">
                    <button
                      onClick={() => {
                        setServerType('emby');
                        setCurrentStep(2);
                      }}
                      className="button-md relative z-10 inline-flex h-full w-full items-center justify-center rounded-md border border-gray-600 bg-transparent px-4 py-2 text-sm font-medium leading-5 text-white transition duration-150 ease-in-out hover:z-20 hover:border-gray-200 focus:z-20 focus:border-gray-100 focus:outline-none active:border-gray-100"
                    >
                      {intl.formatMessage(messages.configemby)}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          )}
          {currentStep === 2 && (
            <div className="mb-4">
              <label htmlFor="setupToken" className="text-label">
                {intl.formatMessage(messages.setuptoken)}
              </label>
              <p className="mb-2 text-sm text-gray-300">
                {intl.formatMessage(messages.setuptokentip)}
              </p>
              <div className="form-input-field">
                <input
                  id="setupToken"
                  type="text"
                  autoComplete="off"
                  onChange={(e) => {
                    setupToken.current = e.target.value.trim();
                  }}
                />
              </div>
            </div>
          )}
          {currentStep === 2 &&
            (serverType === 'jellyfin' ? (
              <SetupJellyfinLogin
                onCancel={() => setCurrentStep(1)}
                onComplete={() => setCurrentStep(3)}
              />
            ) : serverType === 'emby' ? (
              <SetupEmbyLogin
                onCancel={() => setCurrentStep(1)}
                onComplete={() => setCurrentStep(3)}
              />
            ) : (
              <SetupLogin
                onCancel={() => setCurrentStep(1)}
                onComplete={() => setCurrentStep(3)}
              />
            ))}
          {currentStep === 3 && (
            <div className="p-2">
              {serverType === 'jellyfin' ? (
                <SettingsJellyfinSetup />
              ) : serverType === 'emby' ? (
                <SettingsEmbySetup />
              ) : (
                <SettingsPlexSetup />
              )}
              <div className="flex justify-end">
                <Button
                  buttonType="primary"
                  disabled={!mediaServerSettingsComplete}
                  onClick={() => setCurrentStep(4)}
                >
                  {intl.formatMessage(messages.continue)}
                </Button>
              </div>
            </div>
          )}
          {currentStep === 4 && (
            <div className="p-2">
              <div className="mb-6">
                <p className="text-sm text-gray-300">
                  {intl.formatMessage(messages.externalfoldersnote)}
                </p>
              </div>
              <SettingsFolders />
              <div className="flex justify-end space-x-2">
                <Button buttonType="default" onClick={() => setCurrentStep(5)}>
                  {intl.formatMessage(messages.skip)}
                </Button>
                <Button buttonType="primary" onClick={() => setCurrentStep(5)}>
                  {intl.formatMessage(messages.continue)}
                </Button>
              </div>
            </div>
          )}
          {currentStep === 5 && (
            <div className="p-2">
              <div className="mb-6">
                <p className="text-sm text-gray-300">
                  {intl.formatMessage(messages.gluetunnote)}
                </p>
              </div>
              <SettingsGluetun />
              <div className="flex justify-end space-x-2">
                <Button buttonType="default" onClick={() => setCurrentStep(6)}>
                  {intl.formatMessage(messages.skip)}
                </Button>
                <Button buttonType="primary" onClick={() => setCurrentStep(6)}>
                  {intl.formatMessage(messages.continue)}
                </Button>
              </div>
            </div>
          )}
          {currentStep === 6 && (
            <div className="p-2">
              <SettingsQbittorrent />
              <div className="flex justify-end space-x-2">
                <Button buttonType="default" onClick={() => setCurrentStep(7)}>
                  {intl.formatMessage(messages.skip)}
                </Button>
                <Button buttonType="primary" onClick={() => setCurrentStep(7)}>
                  {intl.formatMessage(messages.continue)}
                </Button>
              </div>
            </div>
          )}
          {currentStep === 7 && (
            <div>
              <p className="mb-6 text-sm text-gray-300">
                {intl.formatMessage(messages.servicesnote)}
              </p>
              <div className="flex justify-end">
                <Button
                  buttonType="primary"
                  onClick={() => finishSetup()}
                  disabled={isUpdating}
                >
                  {isUpdating
                    ? intl.formatMessage(messages.finishing)
                    : intl.formatMessage(messages.finish)}
                </Button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};

export default Setup;

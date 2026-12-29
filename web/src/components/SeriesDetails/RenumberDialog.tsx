import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';
import { code } from './types';

interface Renumbered {
  title: string;
  season: number;
  episode: number;
  newSeason: number;
  newEpisode: number;
  removed?: boolean;
}

interface Plan {
  changes: Renumbered[];
  unmapped: Renumbered[];
  blockers: string[];
}

// Shows what numbering a series by TheTVDB would do, and does it (#800).
const RenumberDialog = ({
  seriesId,
  onClose,
  onDone,
}: {
  seriesId: number;
  onClose: () => void;
  onDone: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const url = `/api/v1/series/${seriesId}/renumber`;
  const { data, error } = useSWR<Plan>(url, {
    revalidateOnFocus: false,
    shouldRetryOnError: false,
  });
  const [applying, setApplying] = useState(false);
  const [refused, setRefused] = useState<string[]>();
  const blockers = refused ?? data?.blockers ?? [];

  const apply = async () => {
    setApplying(true);
    try {
      await axios.post(url);
      addToast(intl.formatMessage(messages.renumbered), {
        appearance: 'success',
        autoDismiss: true,
      });
      onDone();
    } catch (e) {
      const body = axios.isAxiosError(e) ? e.response?.data : undefined;
      setRefused(
        body?.blockers ?? [
          body?.message ?? intl.formatMessage(messages.actionfailed),
        ]
      );
      setApplying(false);
    }
  };

  return (
    <Dialog
      title={intl.formatMessage(messages.tvdbnumbering)}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.close)}
      onOk={apply}
      okText={intl.formatMessage(messages.renumber)}
      okDisabled={!data || applying || blockers.length > 0}
      loading={!data && !error}
      dialogClass="!max-w-3xl"
    >
      {error && (
        <p className="text-red-500">
          {error.response?.data?.message ??
            intl.formatMessage(messages.actionfailed)}
        </p>
      )}
      {data && (
        <div className="max-h-96 space-y-3 overflow-auto text-sm">
          <p>{intl.formatMessage(messages.renumberhelp)}</p>
          {blockers.map((blocker) => (
            <p key={blocker} className="text-red-500">
              {blocker}
            </p>
          ))}
          <h3 className="font-semibold">
            {intl.formatMessage(messages.renumberchanges, {
              count: data.changes.length,
            })}
          </h3>
          <ul>
            {data.changes.map((e) => (
              <li key={`${e.season}x${e.episode}`}>
                {code(e.season, e.episode)} → {code(e.newSeason, e.newEpisode)}{' '}
                {e.title}
              </li>
            ))}
          </ul>
          {data.unmapped.length > 0 && (
            <>
              <h3 className="font-semibold">
                {intl.formatMessage(messages.renumberunmapped, {
                  count: data.unmapped.length,
                })}
              </h3>
              <ul>
                {data.unmapped.map((e) => (
                  <li key={`${e.season}x${e.episode}`}>
                    {code(e.season, e.episode)} {e.title}
                    {e.removed &&
                      ` (${intl.formatMessage(messages.renumberremoved)})`}
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </Dialog>
  );
};

export default RenumberDialog;

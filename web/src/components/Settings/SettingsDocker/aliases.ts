import defineMessages from '@app/utils/defineMessages';

export const aliasMessages = defineMessages(
  'components.Settings.SettingsDocker.aliases',
  {
    groupStatus: 'Status',
    groupLogs: 'Logs and shell',
    groupStack: 'Start, stop and update',
    groupDisk: 'Disk',
    dps: 'List the Castrarium containers, running or not.',
    dpss: 'The same list, as a short table sorted by name.',
    dips: 'IP address of each running Castrarium container.',
    dlogs: 'Follow one container’s log, for example: dlogs castrarium-app',
    dclogs: 'Follow the logs of the whole stack.',
    dexec: 'Run a command in a container, for example: dexec castrarium-app sh',
    cdd: 'Go to the Castrarium folder.',
    dcrun:
      'docker compose for this install, including docker-compose.override.yml.',
    dcall: 'The same, including Gluetun and qBittorrent.',
    dcup: 'Create or update the stack and start it. Builds from source if this install does.',
    dcdown:
      'Stop and remove every container. Your data folders are kept. Start Gluetun and qBittorrent again from Settings > Downloaders.',
    dcstop: 'Stop the stack without removing it. Gluetun and qBittorrent are left to Settings > Downloaders.',
    dcstart: 'Start the containers that dcstop stopped.',
    dcrestart: 'Restart the stack, leaving Gluetun and qBittorrent running as they are.',
    dcrec: 'Recreate the containers, even if nothing changed.',
    dcpull: 'Download newer images. Follow with dcup to use them.',
    dstop: 'Stop one container, for example: dstop castrarium-grabber',
    ddf: 'Disk space used by Docker, for everything on this host.',
    dlogsize: 'Size of each Castrarium container’s log file.',
  }
);

type Alias = {
  name: keyof typeof aliasMessages;
  command: string;
};

// The commands run through $CDOCKER so that people in the docker group can
// drop the sudo. Keep docs/docker-aliases.md in step with this list.
export const aliasGroups: {
  title: keyof typeof aliasMessages;
  aliases: Alias[];
}[] = [
  {
    title: 'groupStatus',
    aliases: [
      { name: 'dps', command: `alias dps='$CDOCKER ps -a --filter name=^castrarium-'` },
      {
        name: 'dpss',
        command: `alias dpss='$CDOCKER ps -a --filter name=^castrarium- --format "table {{.Names}}\\t{{.State}}\\t{{.Status}}\\t{{.Image}}" | (IFS= read -r head; printf "%s\\n" "$head"; sort)'`,
      },
      {
        name: 'dips',
        command: `alias dips='$CDOCKER ps -q --filter name=^castrarium- | xargs -r $CDOCKER inspect -f "{{.Name}}{{range .NetworkSettings.Networks}} {{.IPAddress}}{{end}}" | sed "s#^/##" | sort | column -t'`,
      },
    ],
  },
  {
    title: 'groupLogs',
    aliases: [
      { name: 'dlogs', command: `alias dlogs='$CDOCKER logs -tf --tail=50'` },
      { name: 'dclogs', command: `alias dclogs='dcall logs -tf --tail=50'` },
      { name: 'dexec', command: `alias dexec='$CDOCKER exec -ti'` },
    ],
  },
  {
    title: 'groupStack',
    aliases: [
      { name: 'cdd', command: `alias cdd='cd "$CASTRARIUM_DIR"'` },
      {
        name: 'dcrun',
        command: `alias dcrun='$CDOCKER compose --project-directory "$CASTRARIUM_DIR"'`,
      },
      { name: 'dcall', command: `alias dcall='dcrun --profile downloaders'` },
      { name: 'dcup', command: `alias dcup='dcrun up -d --build --remove-orphans'` },
      { name: 'dcdown', command: `alias dcdown='dcall down --remove-orphans'` },
      { name: 'dcstop', command: `alias dcstop='dcrun stop'` },
      { name: 'dcstart', command: `alias dcstart='dcrun start'` },
      { name: 'dcrestart', command: `alias dcrestart='dcrun restart'` },
      { name: 'dcrec', command: `alias dcrec='dcrun up -d --force-recreate'` },
      { name: 'dcpull', command: `alias dcpull='dcrun pull --ignore-buildable'` },
      { name: 'dstop', command: `alias dstop='$CDOCKER stop'` },
    ],
  },
  {
    title: 'groupDisk',
    aliases: [
      { name: 'ddf', command: `alias ddf='$CDOCKER system df'` },
      {
        name: 'dlogsize',
        command: `alias dlogsize='$CDOCKER ps -aq --filter name=^castrarium- | xargs -r $CDOCKER inspect -f "{{.LogPath}}" | xargs -r sudo du -ch | sort -h'`,
      },
    ],
  },
];

// Pasted into a shell opened in the Castrarium folder: writes
// ~/.castrarium_aliases, loads it now and from ~/.bashrc.
export const installScript = [
  `printf 'CASTRARIUM_DIR=%q\\n' "$PWD" > ~/.castrarium_aliases`,
  `cat >> ~/.castrarium_aliases <<'CASTRARIUM'`,
  '# Change to "docker" if your user is in the docker group.',
  'CDOCKER="sudo docker"',
  ...aliasGroups.flatMap((group) => group.aliases.map((a) => a.command)),
  'CASTRARIUM',
  `grep -qF '.castrarium_aliases' ~/.bashrc 2>/dev/null || echo '. ~/.castrarium_aliases' >> ~/.bashrc`,
  '. ~/.castrarium_aliases',
].join('\n');

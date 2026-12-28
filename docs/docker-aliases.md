# Shell aliases: review of the supplied list (#482)

The aliases are listed on **Settings > Docker** (source:
`web/src/components/Settings/SettingsDocker/aliases.ts`). The commands and
descriptions there were written for Castrarium; no text was copied from the
project the supplied list appears to come from, whose licence was not checked.

"Adjust" means the name is kept and the command is now limited to Castrarium's
containers or compose project, or uses our paths.

| Alias | Decision | Reason |
|---|---|---|
| `dps`, `dpss`, `dips`, `dlogsize` | Adjust | Show only `castrarium-*` containers |
| `ddf` | Keep | Read only |
| `dexec`, `dlogs`, `dstop` | Keep | You name the container; `dlogs` as supplied |
| `dcrun`, `dcup`, `dcdown`, `dcstop`, `dcstart`, `dcrestart`, `dcrec`, `dcpull`, `dclogs` | Adjust | Use our folder and compose files; no per-host file |
| `cdd` | Adjust | Goes to `$CASTRARIUM_DIR` |
| `dcall` | New | Adds the `downloaders` profile (Gluetun, qBittorrent) |
| `dstopall`, `drm` | Drop | Act on every container on the host; `dcstop` and `dcdown` do ours |
| `dprunevol`, `dprunesys`, `ddelimages`, `derase`, `dprune` | Drop | Remove images or volumes belonging to anything on the host |
| `traefiklogs` | Drop | We ship no Traefik |
| `cscli`, `csdecisions`, `csalerts`, `csinspect`, `cshubs`, `csparsers`, `cscollections`, `cshubupdate`, `cshubupgrade`, `csmetrics`, `csmachines`, `csbouncers`, `csfbstatus`, `csfbstart`, `csfbstop`, `csfbrestart`, `csbrestart`, `tailcsfb` | Drop | We ship no CrowdSec; `csbrestart` also calls a missing `dcrec2` |
| `tailkern`, `tailauth` | Drop | Host logs, not Castrarium |
| `cd..`, `..`, `...`, `.3`, `.4`, `.5`, `up`, `back`, `home`, `ls`, `ll`, `lt`, `lsr`, `mkdir`, `cp`, `mv` | Drop | General shell preference; some change how standard commands behave |
| `fdisk`, `uuid`, `mounts`, `dirsize`, `dirusage`, `diskusage`, `partusage`, `space`, `disks`, `space-usage`, `inode-usage`, `biggest`, `recent`, `tree` | Drop | General storage commands |
| `meminfo`, `psmem`, `psmem10`, `pscpu`, `pscpu10`, `cpuinfo`, `gpumeminfo`, `free` | Drop | General monitoring |
| `ports`, `showlistening`, `ping`, `myip`, `localip`, `header`, `dnscheck`, `connections`, `bandwidth` | Drop | General networking |
| `update`, `upgrade`, `install`, `finstall`, `rinstall`, `uninstall`, `search`, `addkey` | Drop | System packages |
| `ctlreload`, `ctlstart`, `ctlstop`, `ctlrestart`, `ctlstatus`, `ctlenable`, `ctldisable`, `ctlactive`, `ufwenable`, `ufwdisable`, `ufwallow`, `ufwlimit`, `ufwlist`, `ufwdelete`, `ufwreload` | Drop | Host services and firewall |
| `servicelist`, `servicestatus`, `servicestop`, `servicehstop`, `servicestart`, `servicehstart`, `servicerestart`, `restartdocker` | Drop | Synology only |
| `untargz`, `untarbz`, `lstargz`, `lstarbz`, `targz`, `tarbz` | Drop | General archive commands |
| `reload`, `aliases`, `hosts`, `bashrc`, `PS1` | Drop | Personal shell settings; `aliases` and friends use `$DEPLOYRR_EDITOR` |

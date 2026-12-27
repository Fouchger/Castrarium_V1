// Ported from Radarr's formatBitrate and MediaInfo formatting.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

/** Bits per second in decimal units, as Radarr shows them. */
export const formatBitrate = (bitsPerSecond: number) => {
  const units = ['bit', 'kbit', 'Mbit', 'Gbit'];
  const i = bitsPerSecond
    ? Math.min(
        Math.floor(Math.log10(bitsPerSecond) / 3),
        units.length - 1
      )
    : 0;
  return `${Math.round((bitsPerSecond / 1000 ** i) * 10) / 10} ${units[i]}/s`;
};

/** A media info property's name as a heading: "videoBitDepth" → "Video Bit Depth". */
export const mediaInfoTitle = (key: string) =>
  key.replace(/([A-Z])/g, ' $1').replace(/^./, (c) => c.toUpperCase());

/** Compares file names with their numbers in order. */
export const naturalCompare = (a: string, b: string) =>
  a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' });

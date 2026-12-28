// Token lists of Sonarr's and Radarr's NamingModal.tsx. Tokens Castrarium
// has nothing to fill with (custom formats, absolute numbers, TVDB and
// TVmaze ids, season titles, release hashes, translated titles, 3D) are left
// out. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import type messages from './messages';

export interface Token {
  token: string;
  example: string;
}

export interface TokenGroup {
  legend: keyof typeof messages;
  tokens: Token[];
  footnote?: keyof typeof messages;
  caption?: keyof typeof messages;
  wide?: boolean;
  // A preset replaces the whole name.
  replaces?: boolean;
}

export interface TokenOptions {
  media: 'series' | 'movie';
  season?: boolean;
  episode?: boolean;
  daily?: boolean;
  anime?: boolean;
  // The quality, media info and release tokens of a file name.
  file?: boolean;
}

const t = (token: string, example: string): Token => ({ token, example });

const episodePresets = [
  t(
    '{Series TitleYear} - S{season:00}E{episode:00} - {Episode CleanTitle} {Quality Full}',
    "The Series Title's! (2010) - S01E01 - Episode Title WEBDL-1080p Proper"
  ),
  t(
    '{Series TitleYear} - {season:0}x{episode:00} - {Episode CleanTitle} {Quality Full}',
    "The Series Title's! (2010) - 1x01 - Episode Title WEBDL-1080p Proper"
  ),
  t(
    '{Series.CleanTitleYear}.S{season:00}E{episode:00}.{Episode.CleanTitle}.{Quality.Full}',
    "The.Series.Title's!.2010.S01E01.Episode.Title.WEBDL-1080p.Proper"
  ),
];

const dailyPresets = [
  t(
    '{Series TitleYear} - {Air-Date} - {Episode CleanTitle} {Quality Full}',
    "The Series Title's! (2010) - 2013-10-30 - Episode Title WEBDL-1080p Proper"
  ),
  t(
    '{Series.CleanTitleYear}.{Air.Date}.{Episode.CleanTitle}.{Quality.Full}',
    "The.Series.Title's!.2010.2013.10.30.Episode.Title.WEBDL-1080p.Proper"
  ),
];

const moviePresets = [
  t(
    '{Movie Title} ({Release Year}) - {Edition Tags }{[Custom Formats]}{[Quality Full]}{-Release Group}',
    'The Movie - Title (2010) - Ultimate Extended Edition [Bluray-1080p Proper]-EVOLVE'
  ),
  t(
    '{Movie CleanTitle} {Release Year} - {Edition Tags }{[Custom Formats]}{[Quality Full]}{-Release Group}',
    'The Movie Title 2010 - Ultimate Extended Edition [Bluray-1080p Proper]-EVOLVE'
  ),
  t(
    '{Movie.CleanTitle}{.Release.Year}{.Edition.Tags}{.Custom.Formats}{.Quality.Full}{-Release Group}',
    'The.Movie.Title.2010.Ultimate.Extended.Edition.Bluray-1080p.Proper-EVOLVE'
  ),
];

const seriesTokens = [
  t('{Series Title}', "The Series Title's!"),
  t('{Series CleanTitle}', "The Series Title's!"),
  t('{Series TitleYear}', "The Series Title's! (2010)"),
  t('{Series CleanTitleYear}', "The Series Title's! 2010"),
  t('{Series TitleWithoutYear}', "The Series Title's!"),
  t('{Series CleanTitleWithoutYear}', "The Series Title's!"),
  t('{Series TitleThe}', "Series Title's!, The"),
  t('{Series CleanTitleThe}', "Series Title's!, The"),
  t('{Series TitleTheYear}', "Series Title's!, The (2010)"),
  t('{Series CleanTitleTheYear}', "Series Title's!, The 2010"),
  t('{Series TitleTheWithoutYear}', "Series Title's!, The"),
  t('{Series CleanTitleTheWithoutYear}', "Series Title's!, The"),
  t('{Series TitleFirstCharacter}', 'S'),
  t('{Series Year}', '2010'),
];

const movieTokens = [
  t('{Movie Title}', "Movie's Title"),
  t('{Movie CleanTitle}', 'Movies Title'),
  t('{Movie TitleThe}', "Movie's Title, The"),
  t('{Movie CleanTitleThe}', 'Movies Title, The'),
  t('{Movie OriginalTitle}', 'Τίτλος ταινίας'),
  t('{Movie CleanOriginalTitle}', 'Τίτλος ταινίας'),
  t('{Movie TitleFirstCharacter}', 'M'),
  t('{Movie Collection}', 'The Movie Collection'),
  t('{Movie CollectionThe}', "Movie's Collection, The"),
  t('{Movie CleanCollectionThe}', 'Movies Collection, The'),
  t('{Movie Certification}', 'R'),
  t('{Release Year}', '2009'),
];

const mediaInfoTokens = [
  t('{MediaInfo Simple}', 'x264 DTS'),
  t('{MediaInfo Full}', 'x264 DTS [EN+DE]'),
  t('{MediaInfo AudioCodec}', 'DTS'),
  t('{MediaInfo AudioChannels}', '5.1'),
  t('{MediaInfo AudioLanguages}', '[EN+DE]'),
  t('{MediaInfo AudioLanguagesAll}', '[EN]'),
  t('{MediaInfo SubtitleLanguages}', '[DE]'),
  t('{MediaInfo VideoCodec}', 'x264'),
  t('{MediaInfo VideoBitDepth}', '10'),
  t('{MediaInfo VideoDynamicRange}', 'HDR'),
  t('{MediaInfo VideoDynamicRangeType}', 'DV HDR10'),
];

export function tokenGroups(o: TokenOptions): TokenGroup[] {
  const movie = o.media === 'movie';
  const groups: (TokenGroup | false | undefined)[] = [
    (o.episode || (movie && o.file)) && {
      legend: 'presets',
      caption: 'presetshelp',
      wide: true,
      replaces: true,
      tokens: movie
        ? moviePresets
        : [...(o.daily ? dailyPresets : []), ...episodePresets],
    },
    movie
      ? { legend: 'movie', tokens: movieTokens, footnote: 'moviefootnote' }
      : { legend: 'series', tokens: seriesTokens, footnote: 'seriesfootnote' },
    movie
      ? {
          legend: 'movieid',
          tokens: [t('{ImdbId}', 'tt12345'), t('{TmdbId}', '123456')],
        }
      : {
          legend: 'seriesid',
          tokens: [t('{ImdbId}', 'tt12345'), t('{TmdbId}', '11223')],
        },
    o.season && {
      legend: 'season',
      tokens: [t('{season:0}', '1'), t('{season:00}', '01')],
    },
    o.episode && {
      legend: 'episode',
      tokens: [t('{episode:0}', '1'), t('{episode:00}', '01')],
    },
    o.episode && {
      legend: 'airdate',
      tokens: [t('{Air-Date}', '2016-03-20'), t('{Air Date}', '2016 03 20')],
    },
    o.episode && {
      legend: 'episodetitle',
      footnote: 'episodetitlefootnote',
      tokens: [
        t('{Episode Title}', "Episode's Title"),
        t('{Episode CleanTitle}', 'Episodes Title'),
      ],
    },
    o.file && {
      legend: 'quality',
      tokens: [
        t('{Quality Full}', 'WEBDL-1080p Proper'),
        t('{Quality Title}', 'WEBDL-1080p'),
      ],
    },
    o.file && {
      legend: 'mediainfo',
      tokens: mediaInfoTokens,
      footnote: 'mediainfofootnote',
    },
    o.file && {
      legend: movie ? 'releasegroup' : 'other',
      tokens: [t('{Release Group}', 'Rls Grp')],
      footnote: 'releasegroupfootnote',
    },
    o.file &&
      movie && {
        legend: 'edition',
        tokens: [t('{Edition Tags}', 'IMAX')],
        footnote: 'editionfootnote',
      },
    o.file && {
      legend: 'original',
      wide: true,
      tokens: movie
        ? [
            t('{Original Title}', 'Movie.Title.HDTV.x264-EVOLVE'),
            t('{Original Filename}', 'movie title hdtv.x264-Evolve'),
          ]
        : [
            t(
              '{Original Title}',
              "The.Series.Title's!.S01E01.WEBDL.1080p.x264-EVOLVE"
            ),
            t(
              '{Original Filename}',
              "the.series.title's!.s01e01.webdl.1080p.x264-EVOLVE"
            ),
          ],
    },
  ];
  return groups.filter((g): g is TokenGroup => !!g);
}

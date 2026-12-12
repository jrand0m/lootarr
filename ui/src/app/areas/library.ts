// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import Movies from '../screens/library/Movies.svelte';
import MovieDetail from '../screens/library/MovieDetail.svelte';
import SeriesList from '../screens/library/Series.svelte';
import SeriesDetail from '../screens/library/SeriesDetail.svelte';
import Artists from '../screens/library/Artists.svelte';
import ArtistDetail from '../screens/library/ArtistDetail.svelte';
import AlbumDetail from '../screens/library/AlbumDetail.svelte';
import Recycle from '../screens/library/Recycle.svelte';
import Unmapped from '../screens/library/Unmapped.svelte';
import type { AreaModule } from '../areas';

export const screens = {
  movies: Movies, add: Movies, movie: MovieDetail,
  series: SeriesList, addSeries: SeriesList, show: SeriesDetail,
  artists: Artists, addArtist: Artists, artist: ArtistDetail, album: AlbumDetail,
  recycle: Recycle, unmapped: Unmapped,
} as unknown as AreaModule['screens'];
